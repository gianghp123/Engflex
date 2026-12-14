package services

import (
	"context"
	"errors"
	"log/slog"
	"sort"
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
	// Forget resets one card to a fresh new card (due now, memory wiped).
	Forget(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error)
	// Relearn resets the chosen cards and answers with a ready-to-serve
	// scoped session payload (per-grade previews included). It bypasses the
	// daily queue caps: the learner picked these words explicitly.
	Relearn(ctx context.Context, userID string, itemIDs []string) (*ReviewQueue, error)
	// Today lists the words graded within the learner's study day — the
	// empty session's fast-forget list.
	Today(ctx context.Context, userID string, tzOffsetMin *int) ([]*models.UserVocabulary, error)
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

// ReviewCounts is the Anki-style remaining trio: never-reviewed, in a
// learning/relearning step, and scheduled-review cards due right now.
type ReviewCounts struct {
	New      int
	Learning int
	Review   int
}

// ReviewQueue is the session payload: served cards, the remaining trio (the
// served list can be smaller when caps truncate it), and the day's limits.
type ReviewQueue struct {
	Items  []*ReviewCard
	Counts ReviewCounts
	Limits *models.UserSettings
}

type reviewService struct {
	userVocab repositories.UserVocabularyRepository
	logs      repositories.VocabularyReviewLogRepository
	settings  repositories.UserSettingsRepository
}

// NewReviewService builds the review loop over its three repositories.
// Scheduling parameters come from the learner's settings row per call (see
// schedulerFor); the weights stay the library's population default, and
// per-user weight training is a future optimizer pass over review logs.
func NewReviewService(
	userVocab repositories.UserVocabularyRepository,
	logs repositories.VocabularyReviewLogRepository,
	settings repositories.UserSettingsRepository,
) ReviewService {
	return &reviewService{
		userVocab: userVocab,
		logs:      logs,
		settings:  settings,
	}
}

// schedulerFor builds a stateless FSRS scheduler from the learner's settings
// row: desired retention and the maximum interval are per-user settings, not
// hardcoded library defaults. The library validates the parameters and falls
// back to its defaults for anything out of range.
func schedulerFor(settings *models.UserSettings) *fsrs.FSRS {
	params := fsrs.DefaultParam()
	params.RequestRetention = settings.RequestRetention
	params.MaximumInterval = float64(settings.MaximumInterval)
	return fsrs.NewFSRS(params)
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

// toCard projects a persisted row onto the go-fsrs Card. RemainingSteps is
// round-tripped from the row — without it a reloaded Learning/Relearning
// card loses its in-session sub-steps and jumps to review on the next
// grade. ScheduledDays (the interval the card currently waits on) is
// derived from due and last review; the library re-derives elapsed days
// from LastReview itself.
func (s *reviewService) toCard(row *models.UserVocabulary) fsrs.Card {
	card := fsrs.Card{
		Stability:      row.Stability,
		Difficulty:     row.Difficulty,
		Reps:           uint64(maxInt(row.Reps, 0)),
		Lapses:         uint64(maxInt(row.Lapses, 0)),
		RemainingSteps: maxInt(row.RemainingSteps, 0),
		State:          toFSRSState(row.State),
	}
	if row.SRSDueAt != nil {
		card.Due = *row.SRSDueAt
	}
	if row.LastReviewedAt != nil {
		card.LastReview = *row.LastReviewedAt
		if row.SRSDueAt != nil {
			days := int(row.SRSDueAt.Sub(*row.LastReviewedAt).Hours() / 24)
			if days > 0 {
				card.ScheduledDays = uint64(days)
			}
		}
	}
	return card
}

// settingsOrDefault returns the learner's caps, falling back to the defaults
// when the central settings row does not exist yet.
func (s *reviewService) settingsOrDefault(ctx context.Context, userID string) (*models.UserSettings, error) {
	got, err := s.settings.Get(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.UserSettings{
			UserID:           userID,
			NewPerDay:        common.DefaultNewPerDay,
			ReviewsPerDay:    common.DefaultReviewsPerDay,
			RequestRetention: common.DefaultRequestRetention,
			MaximumInterval:  common.DefaultMaximumInterval,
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
	scheduler := schedulerFor(settings)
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
	newDue, learningDue, reviewDue, err := s.userVocab.CountDueByLifecycle(ctx, userID, dayStart.Add(24*time.Hour))
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "count due words failed", appErr)
		return nil, appErr
	}

	remainingReviews := maxInt(0, settings.ReviewsPerDay-int(reviewed))
	remainingNew := maxInt(0, settings.NewPerDay-int(introduced))
	servedCap := minInt(limit, remainingReviews)

	// Two constant queries, merged by due order in Go: review-state cards
	// first-class, new cards only as far as the day's budget allows — a wall
	// of never-reviewed rows can never crowd them out of the window.
	reviewRows := []*models.UserVocabulary(nil)
	newRows := []*models.UserVocabulary(nil)
	if servedCap > 0 {
		reviewRows, err = s.userVocab.ListDueReviewState(ctx, userID, servedCap)
		if err != nil {
			appErr := common.FromDBError(err, "user vocabulary")
			logger.Report(ctx, "list due review cards failed", appErr)
			return nil, appErr
		}
		if remainingNew > 0 {
			newRows, err = s.userVocab.ListDueNew(ctx, userID, minInt(remainingNew, servedCap))
			if err != nil {
				appErr := common.FromDBError(err, "user vocabulary")
				logger.Report(ctx, "list due new cards failed", appErr)
				return nil, appErr
			}
		}
	}
	merged := make([]*models.UserVocabulary, 0, len(reviewRows)+len(newRows))
	merged = append(merged, reviewRows...)
	merged = append(merged, newRows...)
	sort.Slice(merged, func(i, j int) bool {
		a, b := merged[i], merged[j]
		aDue, bDue := a.SRSDueAt, b.SRSDueAt
		if aDue == nil || bDue == nil {
			return bDue != nil && aDue == nil
		}
		return aDue.Before(*bDue)
	})
	if len(merged) > servedCap {
		merged = merged[:servedCap]
	}

	now := time.Now().UTC()
	served := make([]*ReviewCard, 0, len(merged))
	for _, row := range merged {
		card, err := s.reviewCard(scheduler, row, now)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "fsrs preview failed", appErr, "itemID", row.ItemID)
			return nil, appErr
		}
		served = append(served, card)
	}

	slog.InfoContext(ctx, "review queue built",
		"new", newDue, "learning", learningDue, "review", reviewDue, "served", len(served))
	return &ReviewQueue{
		Items: served,
		Counts: ReviewCounts{
			New:      int(newDue),
			Learning: int(learningDue),
			Review:   int(reviewDue),
		},
		Limits: settings,
	}, nil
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

	settings, err := s.settingsOrDefault(ctx, userID)
	if err != nil {
		return nil, err
	}
	scheduler := schedulerFor(settings)
	now := time.Now().UTC()
	stateBefore := row.State
	// The log pins the interval the card had actually waited on — read it
	// off the pre-review card before the grade overwrites the row.
	preCard := s.toCard(row)
	review, err := scheduler.Next(preCard, now, toFSRSRating(grade))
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
		ScheduledDays: int(preCard.ScheduledDays),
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
	row.RemainingSteps = int(card.RemainingSteps)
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

// Forget resets one card to a fresh new card — state new, memory state
// wiped, due immediately. The learner's note and where the word came from
// survive (the request only ever names the card); a Manual review log is
// produced by the library but deliberately not persisted: the log table's
// grade CHECK covers the four grading answers, and a forget event carries
// none. The card's own history remains visible on the inspector.
func (s *reviewService) Forget(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error) {
	row, err := s.userVocab.Get(ctx, userID, itemID)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "get card for forget failed", appErr, "itemID", itemID)
		return nil, appErr
	}
	settings, err := s.settingsOrDefault(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	review, err := schedulerFor(settings).Forget(s.toCard(row), now, true)
	if err != nil {
		appErr := common.Internal()
		logger.Report(ctx, "fsrs forget failed", appErr, "itemID", itemID)
		return nil, appErr
	}
	if err := s.persistForgotten(ctx, row, review.Card); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "review forgotten", "itemID", itemID,
		"stateBefore", fromFSRSState(review.ReviewLog.State))
	return row, nil
}

// Relearn resets every chosen card and answers with a scoped session: the
// same shape Queue returns, with the trio seeded as all-new. It deliberately
// bypasses the daily caps (an explicit selection must never be swallowed by
// a spent cap) and returns the cards in the caller's order.
func (s *reviewService) Relearn(ctx context.Context, userID string, itemIDs []string) (*ReviewQueue, error) {
	ids := make([]string, 0, len(itemIDs))
	seen := make(map[string]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		if _, err := utils.ParseUUID(id); err != nil {
			return nil, common.BadRequest("itemId is not a valid uuid")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, common.BadRequest("itemIds must not be empty")
	}
	if len(ids) > common.MaxRelearnWords {
		return nil, common.BadRequest("too many items to relearn at once")
	}

	settings, err := s.settingsOrDefault(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.userVocab.ListByItemIDs(ctx, userID, ids)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "load relearn cards failed", appErr)
		return nil, appErr
	}
	byID := make(map[string]*models.UserVocabulary, len(rows))
	for _, row := range rows {
		byID[row.ItemID] = row
	}
	// Resolve every card before writing: one missing word is a 404 with no
	// partial reset behind it.
	ordered := make([]*models.UserVocabulary, 0, len(ids))
	for _, id := range ids {
		row, ok := byID[id]
		if !ok {
			return nil, common.NotFound("vocabulary item not found")
		}
		ordered = append(ordered, row)
	}

	scheduler := schedulerFor(settings)
	now := time.Now().UTC()
	cards := make([]*ReviewCard, 0, len(ordered))
	for _, row := range ordered {
		review, err := scheduler.Forget(s.toCard(row), now, true)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "fsrs forget failed", appErr, "itemID", row.ItemID)
			return nil, appErr
		}
		if err := s.persistForgotten(ctx, row, review.Card); err != nil {
			return nil, err
		}
		card, err := s.reviewCard(scheduler, row, now)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "fsrs preview failed", appErr, "itemID", row.ItemID)
			return nil, appErr
		}
		cards = append(cards, card)
	}
	slog.InfoContext(ctx, "review cards relearned", "count", len(cards))
	return &ReviewQueue{
		Items:  cards,
		Counts: ReviewCounts{New: len(cards)},
		Limits: settings,
	}, nil
}

// persistForgotten writes the FSRS forget result onto the row and persists
// it. LastReviewedAt stays: the library preserves LastReview, and "last
// reviewed" keeps meaning the last GRADE. A fresh struct keeps the joined
// Item association out of the upsert.
func (s *reviewService) persistForgotten(ctx context.Context, row *models.UserVocabulary, card fsrs.Card) error {
	row.State = fromFSRSState(card.State)
	row.Stability = card.Stability
	row.Difficulty = card.Difficulty
	due := card.Due
	row.SRSDueAt = &due
	row.Reps = int(card.Reps)
	row.Lapses = int(card.Lapses)
	row.RemainingSteps = int(card.RemainingSteps)
	u := &models.UserVocabulary{
		UserID:          row.UserID,
		ItemID:          row.ItemID,
		Note:            row.Note,
		EncounteredForm: row.EncounteredForm,
		State:           row.State,
		Stability:       row.Stability,
		Difficulty:      row.Difficulty,
		Reps:            row.Reps,
		Lapses:          row.Lapses,
		RemainingSteps:  row.RemainingSteps,
		SRSDueAt:        row.SRSDueAt,
		LastReviewedAt:  row.LastReviewedAt,
	}
	if err := s.userVocab.Upsert(ctx, u); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "apply forget failed", appErr, "itemID", row.ItemID)
		return appErr
	}
	return nil
}

// reviewCard builds one served card: the row content/state plus the four
// candidate dues the grade buttons caption themselves with.
func (s *reviewService) reviewCard(scheduler *fsrs.FSRS, row *models.UserVocabulary, now time.Time) (*ReviewCard, error) {
	preview, err := scheduler.Repeat(s.toCard(row), now)
	if err != nil {
		return nil, err
	}
	return &ReviewCard{
		Item:  row.Item,
		State: row,
		Previews: map[enums.ReviewGrade]time.Time{
			enums.ReviewGradeAgain: preview[fsrs.Again].Card.Due,
			enums.ReviewGradeHard:  preview[fsrs.Hard].Card.Due,
			enums.ReviewGradeGood:  preview[fsrs.Good].Card.Due,
			enums.ReviewGradeEasy:  preview[fsrs.Easy].Card.Due,
		},
	}, nil
}

// Today lists the words graded within the learner's study day (04:00
// local): the empty session's fast-forget list.
func (s *reviewService) Today(ctx context.Context, userID string, tzOffsetMin *int) ([]*models.UserVocabulary, error) {
	offset := 0
	if tzOffsetMin != nil {
		offset = *tzOffsetMin
	}
	dayStart := StudyDayStart(time.Now().UTC(), offset)
	rows, err := s.userVocab.ListGradedSince(ctx, userID, dayStart, 50)
	if err != nil {
		appErr := common.FromDBError(err, "review log")
		logger.Report(ctx, "list today's graded words failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "today's graded words listed", "count", len(rows))
	return rows, nil
}
