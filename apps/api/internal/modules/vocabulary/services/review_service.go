package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/utils"
)

// ReviewService owns the FSRS review loop: the due queue with its daily caps,
// the grading transaction (card update + review log insert), and the
// inspector's history. Every grade commits immediately — the log is the
// product's long-term asset, and an abandoned session must not lose it.
type ReviewService interface {
	// Queue builds the review session: due cards under the day's caps, each
	// with the four candidate dues so the grade buttons can caption
	// themselves ("→ 10 phút" / "→ 4 ngày").
	Queue(ctx context.Context, userID string, tzOffsetMin *int, limit int) (*ReviewQueue, error)
	// Grade applies one rating server-authoritatively.
	Grade(ctx context.Context, userID string, req requests.SubmitReview) (*models.UserVocabulary, error)
	// History lists the caller's grades for one item, newest first.
	History(ctx context.Context, userID, itemID string, limit, offset int) ([]*models.VocabularyReviewLog, int64, error)
}

// ReviewCard is one queue entry: the word content, the scheduling state, and
// the per-grade preview dues.
type ReviewCard struct {
	Item     *models.VocabularyItem
	State    *models.UserVocabulary
	Previews map[enums.ReviewGrade]time.Time
}

// ReviewQueue is the session payload: served cards, the full due count (may
// exceed the served list when caps truncate it), and the day's limits.
type ReviewQueue struct {
	Items  []*ReviewCard
	DueNow int
	Limits *models.UserSettings
}

type reviewService struct {
	userVocab repositories.UserVocabularyRepository
	logs      repositories.VocabularyReviewLogRepository
	settings  repositories.UserSettingsRepository
	// scheduler is stateless FSRS math over immutable default weights; safe
	// to share across calls.
	scheduler *fsrs.FSRS
}

// NewReviewService builds the review loop over its three repositories. The
// FSRS scheduler comes preconfigured with the default (population-trained)
// weights; per-user training is a future optimizer pass over review logs.
func NewReviewService(
	userVocab repositories.UserVocabularyRepository,
	logs repositories.VocabularyReviewLogRepository,
	settings repositories.UserSettingsRepository,
) ReviewService {
	return &reviewService{
		userVocab: userVocab,
		logs:      logs,
		settings:  settings,
		scheduler: fsrs.NewFSRS(fsrs.DefaultParam()),
	}
}

func toFSRSState(s enums.CardState) fsrs.State {
	switch s {
	case enums.CardStateLearning:
		return fsrs.Learning
	case enums.CardStateReview:
		return fsrs.Review
	case enums.CardStateRelearning:
		return fsrs.Relearning
	default:
		return fsrs.New
	}
}

func fromFSRSState(s fsrs.State) enums.CardState {
	switch s {
	case fsrs.Learning:
		return enums.CardStateLearning
	case fsrs.Review:
		return enums.CardStateReview
	case fsrs.Relearning:
		return enums.CardStateRelearning
	default:
		return enums.CardStateNew
	}
}

func toFSRSRating(g enums.ReviewGrade) fsrs.Rating {
	switch g {
	case enums.ReviewGradeAgain:
		return fsrs.Again
	case enums.ReviewGradeHard:
		return fsrs.Hard
	case enums.ReviewGradeEasy:
		return fsrs.Easy
	default:
		return fsrs.Good
	}
}

// toCard projects a persisted row onto the go-fsrs Card. Elapsed days are the
// library's business (derived from LastReview); we carry only what we store.
func (s *reviewService) toCard(row *models.UserVocabulary) fsrs.Card {
	card := fsrs.Card{
		Stability:  row.Stability,
		Difficulty: row.Difficulty,
		Reps:       uint64(maxInt(row.Reps, 0)),
		Lapses:     uint64(maxInt(row.Lapses, 0)),
		State:      toFSRSState(row.State),
	}
	if row.SRSDueAt != nil {
		card.Due = *row.SRSDueAt
	}
	if row.LastReviewedAt != nil {
		card.LastReview = *row.LastReviewedAt
	}
	return card
}

// settingsOrDefault returns the learner's caps, falling back to the defaults
// when the central settings row does not exist yet.
func (s *reviewService) settingsOrDefault(ctx context.Context, userID string) (*models.UserSettings, error) {
	got, err := s.settings.Get(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.UserSettings{
			UserID:        userID,
			NewPerDay:     common.DefaultNewPerDay,
			ReviewsPerDay: common.DefaultReviewsPerDay,
		}, nil
	}
	if err != nil {
		appErr := common.FromDBError(err, "user settings")
		logger.Report(ctx, "get review settings failed", appErr)
		return nil, appErr
	}
	return got, nil
}

func (s *reviewService) Queue(ctx context.Context, userID string, tzOffsetMin *int, limit int) (*ReviewQueue, error) {
	settings, err := s.settingsOrDefault(ctx, userID)
	if err != nil {
		return nil, err
	}
	offset := 0
	if tzOffsetMin != nil {
		offset = *tzOffsetMin
	}
	dayStart := StudyDayStart(time.Now().UTC(), offset)
	reviewed, err := s.logs.CountByUserSince(ctx, userID, dayStart)
	if err != nil {
		appErr := common.FromDBError(err, "review log")
		logger.Report(ctx, "count reviews for caps failed", appErr)
		return nil, appErr
	}
	introduced, err := s.logs.CountNewIntroducedSince(ctx, userID, dayStart)
	if err != nil {
		appErr := common.FromDBError(err, "review log")
		logger.Report(ctx, "count new introductions for caps failed", appErr)
		return nil, appErr
	}
	dueNow, err := s.userVocab.CountDue(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "count due words failed", appErr)
		return nil, appErr
	}

	remainingReviews := maxInt(0, settings.ReviewsPerDay-int(reviewed))
	remainingNew := maxInt(0, settings.NewPerDay-int(introduced))
	// Fetch a wider page than the serve limit: new cards beyond the day's
	// budget are skipped below, and review-state cards due after them must
	// still be reachable. Still bounded well under MaxPageSize.
	rows, err := s.userVocab.ListDue(ctx, userID, minInt(limit*2, 50))
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "list due words failed", appErr)
		return nil, appErr
	}

	now := time.Now().UTC()
	served := make([]*ReviewCard, 0, len(rows))
	servedNew := 0
	for _, row := range rows {
		if len(served) >= limit || len(served) >= remainingReviews {
			break
		}
		if row.State == enums.CardStateNew {
			if servedNew >= remainingNew {
				continue // this fresh word waits for tomorrow's budget
			}
			servedNew++
		}
		preview, err := s.scheduler.Repeat(s.toCard(row), now)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "fsrs preview failed", appErr, "itemID", row.ItemID)
			return nil, appErr
		}
		served = append(served, &ReviewCard{
			Item:  row.Item,
			State: row,
			Previews: map[enums.ReviewGrade]time.Time{
				enums.ReviewGradeAgain: preview[fsrs.Again].Card.Due,
				enums.ReviewGradeHard:  preview[fsrs.Hard].Card.Due,
				enums.ReviewGradeGood:  preview[fsrs.Good].Card.Due,
				enums.ReviewGradeEasy:  preview[fsrs.Easy].Card.Due,
			},
		})
	}

	slog.InfoContext(ctx, "review queue built", "dueNow", dueNow, "served", len(served))
	return &ReviewQueue{Items: served, DueNow: int(dueNow), Limits: settings}, nil
}

func (s *reviewService) Grade(ctx context.Context, userID string, req requests.SubmitReview) (*models.UserVocabulary, error) {
	grade := enums.ReviewGrade(req.Grade)
	switch grade {
	case enums.ReviewGradeAgain, enums.ReviewGradeHard, enums.ReviewGradeGood, enums.ReviewGradeEasy:
		// valid member
	default:
		// Pure validation 4xx stays silent (file precedent).
		return nil, common.BadRequest("grade must be one of again, hard, good, easy")
	}
	row, err := s.userVocab.Get(ctx, userID, req.ItemID)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "get card for review failed", appErr, "itemID", req.ItemID)
		return nil, appErr
	}

	now := time.Now().UTC()
	stateBefore := row.State
	review, err := s.scheduler.Next(s.toCard(row), now, toFSRSRating(grade))
	if err != nil {
		appErr := common.Internal()
		logger.Report(ctx, "fsrs next failed", appErr, "itemID", req.ItemID)
		return nil, appErr
	}
	card := review.Card

	// Elapsed days for the log: how long the card had actually waited.
	elapsed := 0
	if row.LastReviewedAt != nil {
		elapsed = maxInt(0, int(now.Sub(*row.LastReviewedAt).Hours()/24))

	}
	log := &models.VocabularyReviewLog{
		ID:     utils.NewUUIDString(),
		UserID: userID,
		ItemID: req.ItemID,
		Grade:  grade,
		// StateBefore is the lifecycle the grade came from — the review log
		// pins it because the card row only carries the new state.
		StateBefore:   stateBefore,
		StateAfter:    fromFSRSState(card.State),
		Stability:     card.Stability,
		Difficulty:    card.Difficulty,
		ScheduledDays: int(review.ReviewLog.ScheduledDays),
		ElapsedDays:   elapsed,
		ReviewedAt:    now,
	}

	row.State = fromFSRSState(card.State)
	row.Stability = card.Stability
	row.Difficulty = card.Difficulty
	due := card.Due
	row.SRSDueAt = &due
	row.Reps = int(card.Reps)
	row.Lapses = int(card.Lapses)
	row.LastReviewedAt = &now

	if err := s.userVocab.ApplyReview(ctx, row, log); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "apply review failed", appErr, "itemID", req.ItemID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "review graded", "itemID", req.ItemID, "grade", req.Grade,
		"state", string(row.State), "due", card.Due.Format(time.RFC3339))
	return row, nil
}

func (s *reviewService) History(ctx context.Context, userID, itemID string, limit, offset int) ([]*models.VocabularyReviewLog, int64, error) {
	logs, err := s.logs.ListByItem(ctx, userID, itemID, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "review log")
		logger.Report(ctx, "list review history failed", appErr, "itemID", itemID)
		return nil, 0, appErr
	}
	total, err := s.logs.CountByItem(ctx, userID, itemID)
	if err != nil {
		appErr := common.FromDBError(err, "review log")
		logger.Report(ctx, "count review history failed", appErr, "itemID", itemID)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "review history listed", "itemID", itemID, "total", total)
	return logs, total, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
