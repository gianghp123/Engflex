package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/llm"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/lessons/activityconfig"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/prompts"
	"engflex-api/internal/modules/lessons/schemas"
	"engflex-api/internal/utils"
	"engflex-api/internal/voice/pronunciation"
)

// LessonActivityService owns ordered lesson parts and lesson attempts
// (1 attempt = 1 lesson; per-part results attach to the open run).
type LessonActivityService interface {
	ListByLesson(ctx context.Context, lessonID string) ([]*models.LessonActivity, error)
	GetByID(ctx context.Context, id string) (*models.LessonActivity, error)
	CheckAnswer(ctx context.Context, userID, id, attemptID string, questionIndex int, key string) (*responses.CheckResult, error)
	Pronounce(ctx context.Context, userID, id, attemptID string, itemIndex int, audio []byte, mime string) (*responses.PronunciationResult, error)
	Respeak(ctx context.Context, expectedText string, audio []byte, mime string) (*responses.RespeakResponse, error)
	StartAttempt(ctx context.Context, userID, lessonID string) (*models.Attempt, error)
	GetOpenProgress(ctx context.Context, userID, lessonID string) (*responses.AttemptProgress, error)
	ListProgress(ctx context.Context, userID string) ([]*responses.LessonProgressSummary, error)
	GetLatestSummary(ctx context.Context, userID, lessonID string) (*responses.LessonRunSummary, error)
	GetAttemptHistory(ctx context.Context, userID, lessonID string) (*responses.LessonAttemptHistory, error)
	GetAttemptSummary(ctx context.Context, userID, lessonID, attemptID string) (*responses.LessonRunSummary, error)
	AttachPartResult(ctx context.Context, userID, attemptID, activityID string, entry PartEntry) (*models.Attempt, error)
	ScoreWriting(ctx context.Context, userID, id, attemptID, text, language string) (*responses.WritingScoreResponse, error)
	GetWritingState(ctx context.Context, userID, id, attemptID string) (*responses.WritingStateResponse, error)
	RedactWriting(ctx context.Context, userID, attemptID string) (*models.Attempt, error)
	SaveCurrentActivity(ctx context.Context, userID, lessonID, attemptID, activityID string) error
	SaveActivityState(ctx context.Context, userID, activityID, attemptID string, state json.RawMessage) error
	Create(ctx context.Context, req requests.CreateLessonActivity) (*models.LessonActivity, error)
	Update(ctx context.Context, id string, req requests.UpdateLessonActivity) (*models.LessonActivity, error)
	Delete(ctx context.Context, id string) error
}

type lessonActivityService struct {
	repo     repositories.LessonActivityRepository
	scorer   pronunciation.Scorer
	llm      llm.LLMClient
	attempts repositories.AttemptRepository
	states   repositories.AttemptActivityStateRepository
	lessons  repositories.LessonRepository
	writing  *userRateLimiter
	inflight *inflightGuard
}

// NewLessonActivityService builds the service over repository and client
// interfaces (never concretes, never nil).
func NewLessonActivityService(repo repositories.LessonActivityRepository, scorer pronunciation.Scorer, llm llm.LLMClient, attempts repositories.AttemptRepository, states repositories.AttemptActivityStateRepository, lessons repositories.LessonRepository) LessonActivityService {
	return &lessonActivityService{repo: repo, scorer: scorer, llm: llm, attempts: attempts, states: states, lessons: lessons,
		writing:  newUserRateLimiter(writingRequestsPerMinute, time.Minute),
		inflight: newInflightGuard(1),
	}
}

func (s *lessonActivityService) ListByLesson(ctx context.Context, lessonID string) ([]*models.LessonActivity, error) {
	items, err := s.repo.ListByLesson(ctx, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "list lesson activities failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson activities listed", "lessonID", lessonID, "count", len(items))
	return items, nil
}

func (s *lessonActivityService) GetByID(ctx context.Context, id string) (*models.LessonActivity, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "get lesson activity failed", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson activity found", "id", m.ID)
	return m, nil
}

// loadActivity fetches one activity, mapping DB errors to the API vocabulary.
func (s *lessonActivityService) loadActivity(ctx context.Context, id string) (*models.LessonActivity, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "load lesson activity failed", appErr, "id", id)
		return nil, appErr
	}
	return m, nil
}

// StartAttempt opens one in_progress lesson run, or returns the existing open
// run (idempotent start: refresh/StrictMode retries never fork rows). Lesson
// existence rides the lessons FK (23503 -> 404 via FromDBError); malformed
// ids are 400 here.
func (s *lessonActivityService) StartAttempt(ctx context.Context, userID, lessonID string) (*models.Attempt, error) {
	if _, err := uuid.Parse(lessonID); err != nil {
		return nil, common.BadRequest("invalid lesson id")
	}
	if open, err := s.attempts.GetOpenAttempt(ctx, userID, lessonID); err == nil {
		latestCompleted, lerr := s.attempts.GetLatestCompletedLessonAttempt(ctx, userID, lessonID)
		if lerr != nil && !errors.Is(lerr, gorm.ErrRecordNotFound) {
			logger.Report(ctx, "latest completed attempt lookup failed", common.FromDBError(lerr, "attempt"), "lessonID", lessonID)
		}
		if lerr == nil && latestCompleted.CreatedAt.After(open.CreatedAt) {
			if uerr := s.attempts.AbandonLessonAttempt(ctx, open.ID); uerr != nil {
				appErr := common.FromDBError(uerr, "attempt")
				logger.Report(ctx, "abandon stale attempt failed", appErr, "attemptID", open.ID)
				return nil, appErr
			}
		} else {
			return open, nil
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "find open attempt failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	// Snapshot the activity set now (B8): the denominator this attempt
	// finalizes against is frozen here, so a later activity delete can
	// never shrink it out from under an already-started run.
	activities, err := s.repo.ListByLesson(ctx, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "list activities for attempt snapshot failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	activityIDs := make([]string, len(activities))
	for i, a := range activities {
		activityIDs[i] = a.ID
	}
	m := &models.Attempt{
		UserID:      userID,
		LessonID:    &lessonID,
		Type:        enums.AttemptTypeLesson,
		Status:      enums.AttemptStatusInProgress,
		Result:      []byte(`{}`),
		ActivityIDs: activityIDs,
	}
	if err := s.attempts.Create(ctx, m); err != nil {
		if common.IsUniqueViolation(err) {
			if open, gerr := s.attempts.GetOpenAttempt(ctx, userID, lessonID); gerr == nil {
				return open, nil
			}
		}
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "start attempt failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "attempt started", "lessonID", lessonID)
	return m, nil
}

// GetOpenProgress returns the open run with graded questions rehydrated so
// the client can resume mid-lesson. 404 when no run is open (the caller then
// starts one). Non-checkable entries are omitted from checks (their ids still
// ride in completedParts); outcomes pointing past the current config are
// skipped as stale.
func (s *lessonActivityService) GetOpenProgress(ctx context.Context, userID, lessonID string) (*responses.AttemptProgress, error) {
	if _, err := uuid.Parse(lessonID); err != nil {
		return nil, common.BadRequest("invalid lesson id")
	}
	m, err := s.attempts.GetOpenAttempt(ctx, userID, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Report(ctx, "find open attempt failed", appErr, "lessonID", lessonID)
		}
		return nil, appErr
	}
	parts := decodePartMap(m)
	stateRows, serr := s.states.ListByAttempt(ctx, m.ID)
	if serr != nil {
		appErr := common.FromDBError(serr, "attempt state")
		logger.Report(ctx, "open progress states failed", appErr, "attemptID", m.ID)
		return nil, appErr
	}
	stateByActivity := make(map[string]responses.ActivityState, len(stateRows))
	for _, row := range stateRows {
		var st responses.ActivityState
		if err := json.Unmarshal(row.State, &st); err != nil {
			logger.Report(ctx, "open progress state decode failed", common.Internal(), "activityID", row.ActivityID)
			return nil, common.Internal()
		}
		stateByActivity[row.ActivityID] = st
	}
	currentActivityID := ""
	currentPartNumber := 0
	// One batched read covers the current activity and every part below: the
	// old per-part GetByID loop is gone. A nil lesson id cannot happen for a
	// lesson attempt, but the map stays nil instead of dereferencing blindly.
	var byID map[string]*models.LessonActivity
	if m.LessonID != nil {
		activities, aerr := s.repo.ListByLesson(ctx, *m.LessonID)
		if aerr != nil {
			appErr := common.FromDBError(aerr, "lesson activity")
			logger.Report(ctx, "open progress activities failed", appErr, "lessonID", *m.LessonID)
			return nil, appErr
		}
		byID = make(map[string]*models.LessonActivity, len(activities))
		for _, activity := range activities {
			byID[activity.ID] = activity
		}
	}
	if m.CurrentActivityID != nil {
		currentActivityID = *m.CurrentActivityID
		if current, ok := byID[currentActivityID]; ok {
			currentPartNumber = current.PartNumber
		}
	}
	speaking := map[string]responses.SpeakingPartState{}
	checks := map[string][]responses.CheckedQuestion{}
	for activityID, entry := range parts {
		am, ok := byID[activityID]
		if !ok {
			// A deleted activity is an expected resume shape, not a server
			// fault: 404 logs Warn and stays out of Sentry, like the old
			// per-part NotFound path did.
			logger.Report(ctx, "progress activity missing", common.NotFound("lesson activity"), "activityID", activityID)
			continue
		}
		if am.Type == enums.ActivityTypeSpeaking && entry.Detail != nil {
			raw, merr := json.Marshal(entry.Detail)
			if merr == nil {
				detail := ParsePronounceDetail(raw)
				items := make([]responses.SpeakingItemState, 0, len(detail.Items))
				for key, item := range detail.Items {
					idx, ierr := strconv.Atoi(key)
					if ierr != nil {
						continue
					}
					result := item.Result
					if result == nil {
						result = &responses.PronunciationResult{
							Score: item.Score, PhonemeErrorRate: item.PER, WordErrorRate: item.WER,
							Errors: item.Errors, TotalErrors: item.TotalErrors,
						}
					}
					items = append(items, responses.SpeakingItemState{Index: idx, Result: result})
				}
				sort.Slice(items, func(i, j int) bool { return items[i].Index < items[j].Index })
				speaking[activityID] = responses.SpeakingPartState{Items: items}
			}
		}
		questions, err := activityconfig.QuestionsFor(am.Type, am.Config)
		if errors.Is(err, activityconfig.ErrNotCheckable) {
			continue
		}
		if err != nil {
			logger.Report(ctx, "progress config failed", common.Internal(), "activityID", activityID)
			continue
		}
		var detail CheckPartDetail
		if raw, merr := json.Marshal(entry.Detail); merr != nil || json.Unmarshal(raw, &detail) != nil {
			continue
		}
		var out []responses.CheckedQuestion
		for _, o := range detail.Outcomes {
			if o.Index < 0 || o.Index >= len(questions) {
				continue
			}
			q := questions[o.Index]
			out = append(out, responses.CheckedQuestion{Index: o.Index, Key: o.Key, Correct: o.Correct, CorrectKey: q.AnswerKey, Explanation: q.Explanation})
		}
		if len(out) > 0 {
			checks[activityID] = out
		}
	}
	var summary responses.AttemptSummary
	if err := utils.Map(&summary, m); err != nil {
		logger.Report(ctx, "progress map failed", common.Internal(), "attemptID", m.ID)
		return nil, common.Internal()
	}
	writing := map[string]responses.WritingProgress{}
	for activityID, entry := range parts {
		if entry.Type != enums.AttemptTypeWriting {
			continue
		}
		raw, merr := json.Marshal(entry.Detail)
		if merr != nil {
			continue
		}
		var detail WritingPartDetail
		if json.Unmarshal(raw, &detail) != nil {
			continue
		}
		writing[activityID] = responses.WritingProgress{
			Text:     detail.RawText,
			Language: llm.LanguageKey(detail.Language),
			Redacted: detail.RawText == "",
		}
	}
	if len(writing) == 0 {
		writing = nil
	}
	completed := make([]string, 0, len(parts))
	for activityID, entry := range parts {
		if entry.Status == PartStatusInProgress {
			continue
		}
		completed = append(completed, activityID)
	}
	sort.Strings(completed)
	slog.InfoContext(ctx, "attempt progress loaded", "attemptID", m.ID, "activities", len(checks), "completed", len(completed))
	return &responses.AttemptProgress{
		Attempt:           summary,
		Checks:            checks,
		CompletedParts:    completed,
		Writing:           writing,
		CurrentActivityID: currentActivityID,
		CurrentPartNumber: currentPartNumber,
		ActivityStates:    stateByActivity,
		Speaking:          speaking,
	}, nil
}

// ListProgress derives one summary per lesson from the caller's lesson
// attempts. The newest completed run is the representative when one exists,
// so starting a replay (a fresh open run) never downgrades a completed
// lesson back to in_progress; without a completed run the newest open run
// represents in-progress lessons. Lessons with only abandoned runs are
// absent — the hub renders them as not started.
func (s *lessonActivityService) ListProgress(ctx context.Context, userID string) ([]*responses.LessonProgressSummary, error) {
	rows, err := s.attempts.ListLessonAttempts(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "list lesson attempts failed", appErr, "userID", userID)
		return nil, appErr
	}
	best := representativeLessonAttempts(rows)
	out := make([]*responses.LessonProgressSummary, 0, len(best))
	for lessonID, m := range best {
		ids := make([]string, 0, 4)
		for activityID, entry := range decodePartMap(m) {
			if entry.Status != PartStatusInProgress {
				ids = append(ids, activityID)
			}
		}
		sort.Strings(ids)
		out = append(out, &responses.LessonProgressSummary{
			LessonID:             lessonID,
			Status:               m.Status,
			CompletedActivityIDs: ids,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LessonID < out[j].LessonID })
	slog.InfoContext(ctx, "lesson progress listed", "userID", userID, "lessons", len(out))
	return out, nil
}

// GetLatestSummary builds the post-lesson recap from the newest completed run:
// the stored per-part scores joined with the lesson's activities for titles and
// lesson order. 404 when the lesson has no completed run yet.
func (s *lessonActivityService) GetLatestSummary(ctx context.Context, userID, lessonID string) (*responses.LessonRunSummary, error) {
	if _, err := uuid.Parse(lessonID); err != nil {
		return nil, common.BadRequest("invalid lesson id")
	}
	m, err := s.attempts.GetLatestCompletedLessonAttempt(ctx, userID, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Report(ctx, "latest lesson attempt failed", appErr, "lessonID", lessonID)
		}
		return nil, appErr
	}
	activities, err := s.repo.ListByLesson(ctx, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "summary activities failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson summary loaded", "lessonID", lessonID, "attemptID", m.ID)
	return s.summaryFor(m, activities), nil
}

const historyLimit = 20

func (s *lessonActivityService) GetAttemptHistory(ctx context.Context, userID, lessonID string) (*responses.LessonAttemptHistory, error) {
	if _, err := uuid.Parse(lessonID); err != nil {
		return nil, common.BadRequest("invalid lesson id")
	}
	rows, err := s.attempts.ListLessonRuns(ctx, userID, lessonID, historyLimit+1)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "list lesson runs failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	activities, err := s.repo.ListByLesson(ctx, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "history activities failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	out := &responses.LessonAttemptHistory{Completed: []responses.LessonAttemptRun{}}
	if len(rows) > 0 && rows[0].Status == enums.AttemptStatusInProgress {
		out.Open = s.attemptRun(rows[0], activities)
	}
	for _, m := range rows {
		if m.Status != enums.AttemptStatusCompleted {
			continue
		}
		if len(out.Completed) >= historyLimit {
			break
		}
		out.Completed = append(out.Completed, *s.attemptRun(m, activities))
	}
	slog.InfoContext(ctx, "lesson attempt history loaded", "lessonID", lessonID, "open", out.Open != nil, "completed", len(out.Completed))
	return out, nil
}

func (s *lessonActivityService) attemptRun(m *models.Attempt, activities []*models.LessonActivity) *responses.LessonAttemptRun {
	partNumbers := make(map[string]int, len(activities))
	for _, a := range activities {
		partNumbers[a.ID] = a.PartNumber
	}
	completed := make([]string, 0)
	for id, entry := range decodePartMap(m) {
		if entry.Status != PartStatusInProgress {
			completed = append(completed, id)
		}
	}
	sort.Strings(completed)
	out := &responses.LessonAttemptRun{
		AttemptID: m.ID, Status: m.Status, Score: m.Score,
		PartsCompleted: len(completed), PartsTotal: len(activities),
		CompletedActivityIDs: completed, CreatedAt: m.CreatedAt,
		CompletedAt: m.SubmittedAt, DurationSec: m.DurationSec,
	}
	if m.CurrentActivityID != nil {
		out.CurrentActivityID = *m.CurrentActivityID
		out.CurrentPartNumber = partNumbers[*m.CurrentActivityID]
	}
	return out
}

func (s *lessonActivityService) GetAttemptSummary(ctx context.Context, userID, lessonID, attemptID string) (*responses.LessonRunSummary, error) {
	if _, err := uuid.Parse(lessonID); err != nil {
		return nil, common.BadRequest("invalid lesson id")
	}
	if _, err := uuid.Parse(attemptID); err != nil {
		return nil, common.BadRequest("invalid attempt id")
	}
	m, err := s.attempts.GetByID(ctx, attemptID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "get lesson attempt failed", appErr, "attemptID", attemptID)
		return nil, appErr
	}
	if m.UserID != userID || m.LessonID == nil || *m.LessonID != lessonID || m.Type != enums.AttemptTypeLesson {
		return nil, common.NotFound("attempt not found")
	}
	activities, err := s.repo.ListByLesson(ctx, lessonID)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "attempt summary activities failed", appErr, "lessonID", lessonID)
		return nil, appErr
	}
	summary := s.summaryFor(m, activities)
	slog.InfoContext(ctx, "lesson attempt summary loaded", "lessonID", lessonID, "attemptID", m.ID, "parts", len(summary.Parts))
	return summary, nil
}

func (s *lessonActivityService) summaryFor(m *models.Attempt, activities []*models.LessonActivity) *responses.LessonRunSummary {
	partsMap := decodePartMap(m)
	parts := make([]responses.LessonPartSummary, 0, len(partsMap))
	for _, a := range activities {
		entry, ok := partsMap[a.ID]
		if !ok {
			continue
		}
		parts = append(parts, responses.LessonPartSummary{
			ActivityID: a.ID, PartNumber: a.PartNumber, Type: a.Type,
			Title: a.Title, Score: entry.Score, Status: entry.Status,
		})
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	return &responses.LessonRunSummary{
		AttemptID: m.ID, Status: m.Status, Score: m.Score, Parts: parts,
		CreatedAt: m.CreatedAt, CompletedAt: m.SubmittedAt,
	}
}

// representativeLessonAttempts picks one attempt per lesson for hub
// progress (rows arrive newest-first): the newest completed run when one
// exists, otherwise the newest run. A replay's fresh open run therefore
// never hides an earlier completion; the open run stays resumable via the
// attempt-history read, which keeps open and completed runs separate.
func representativeLessonAttempts(rows []*models.Attempt) map[string]*models.Attempt {
	best := make(map[string]*models.Attempt, len(rows))
	for _, m := range rows {
		if m.LessonID == nil {
			continue
		}
		current, ok := best[*m.LessonID]
		if !ok {
			best[*m.LessonID] = m
			continue
		}
		if current.Status != enums.AttemptStatusCompleted && m.Status == enums.AttemptStatusCompleted {
			best[*m.LessonID] = m
		}
	}
	return best
}

// loadOwnedAttempt fetches one attempt and proves ownership: foreign ids
// read as 404, never leaking existence. Malformed ids are 400 here (not via
// the repo) so every attach path shares one validation point.
func (s *lessonActivityService) loadOwnedAttempt(ctx context.Context, userID, attemptID string) (*models.Attempt, error) {
	if _, err := uuid.Parse(attemptID); err != nil {
		return nil, common.BadRequest("invalid attempt id")
	}
	m, err := s.attempts.GetByID(ctx, attemptID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "load owned attempt failed", appErr, "attemptID", attemptID)
		return nil, appErr
	}
	if m.UserID != userID {
		return nil, common.NotFound("attempt not found")
	}
	if m.Status != enums.AttemptStatusInProgress {
		return nil, common.Conflict("attempt is closed")
	}
	return m, nil
}

// loadRetryableAttempt fetches one attempt and proves ownership without
// requiring open status. Completion-critical AI (spec §3.3) stays retryable
// after a fallback part finalizes the run: a retry overwrites the same part
// instead of meeting a closed-attempt conflict. Manual attaches
// (CheckAnswer, AttachPartResult) keep the closed guard in loadOwnedAttempt.
func (s *lessonActivityService) loadRetryableAttempt(ctx context.Context, userID, attemptID string) (*models.Attempt, error) {
	if _, err := uuid.Parse(attemptID); err != nil {
		return nil, common.BadRequest("invalid attempt id")
	}
	m, err := s.attempts.GetByID(ctx, attemptID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "load retryable attempt failed", appErr, "attemptID", attemptID)
		return nil, appErr
	}
	if m.UserID != userID {
		return nil, common.NotFound("attempt not found")
	}
	return m, nil
}

// AttachPartResult merges one part entry into the open attempt and finalizes
// inline when the map covers every lesson activity.
func (s *lessonActivityService) AttachPartResult(ctx context.Context, userID, attemptID, activityID string, entry PartEntry) (*models.Attempt, error) {
	m, err := s.loadOwnedAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	parts := decodePartMap(m)
	parts[activityID] = entry
	return s.attachWithMap(ctx, m, parts)
}

// attachWithMap persists one merged part entry, finalizing inline when the
// map covers every lesson activity.
func (s *lessonActivityService) attachWithMap(ctx context.Context, m *models.Attempt, parts map[string]PartEntry) (*models.Attempt, error) {
	encoded, err := encodePartMap(parts)
	if err != nil {
		logger.Report(ctx, "attach encode failed", common.Internal(), "attemptID", m.ID)
		return nil, common.Internal()
	}
	m.Result = encoded
	return s.maybeFinalize(ctx, m, parts)
}

// maybeFinalize completes the attempt when every lesson activity has a
// terminal part; otherwise it persists the merge. Score is the mean of part
// scores.
func (s *lessonActivityService) maybeFinalize(ctx context.Context, m *models.Attempt, parts map[string]PartEntry) (*models.Attempt, error) {
	if m.LessonID == nil {
		logger.Report(ctx, "attempt missing lesson", common.Internal(), "attemptID", m.ID)
		return nil, common.Internal()
	}
	// The attempt's own snapshot is the denominator (B8) — a live
	// ListByLesson would shrink if an activity were deleted mid-run.
	// ActivityIDs is only empty on attempts started before this column
	// existed; those fall back to the old live lookup.
	activityIDs := []string(m.ActivityIDs)
	if len(activityIDs) == 0 {
		activities, err := s.repo.ListByLesson(ctx, *m.LessonID)
		if err != nil {
			appErr := common.FromDBError(err, "lesson activity")
			logger.Report(ctx, "finalize list failed", appErr, "lessonID", *m.LessonID)
			return nil, appErr
		}
		activityIDs = make([]string, len(activities))
		for i, a := range activities {
			activityIDs[i] = a.ID
		}
	}
	complete := len(activityIDs) > 0
	sum := 0.0
	for _, id := range activityIDs {
		p, ok := parts[id]
		if !ok || p.Status == PartStatusInProgress {
			complete = false
			break
		}
		sum += p.Score
	}
	if !complete {
		if err := s.attempts.Update(ctx, m); err != nil {
			appErr := common.FromDBError(err, "attempt")
			logger.Report(ctx, "attach save failed", appErr, "attemptID", m.ID)
			return nil, appErr
		}
		slog.InfoContext(ctx, "part attached", "attemptID", m.ID)
		return m, nil
	}
	mean := sum / float64(len(activityIDs))
	m.Score = &mean
	m.Status = enums.AttemptStatusCompleted
	if err := s.attempts.Update(ctx, m); err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "finalize save failed", appErr, "attemptID", m.ID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "attempt completed", "attemptID", m.ID, "score", mean)
	if err := s.states.DeleteByAttempt(ctx, m.ID); err != nil {
		slog.WarnContext(ctx, "attempt state cleanup failed", "attemptID", m.ID, "error", err)
	}
	return m, nil
}

// mergeWritingUnavailable merges an ai_unavailable marker into an
// already-loaded attempt so the lesson can still finalize; a later retry
// overwrites the same part. Earlier archived tries stay readable.
func (s *lessonActivityService) mergeWritingUnavailable(ctx context.Context, m *models.Attempt, activityID string) (*models.Attempt, error) {
	parts := decodePartMap(m)
	var detail any
	if entry, ok := parts[activityID]; ok {
		if prev, ok := decodeWritingDetail(entry); ok && len(prev.Tries) > 0 {
			detail = WritingPartDetail{Tries: prev.Tries}
		}
	}
	parts[activityID] = PartEntry{Type: enums.AttemptTypeWriting, Status: PartStatusAIUnavailable, Score: 0, Detail: detail}
	return s.attachWithMap(ctx, m, parts)
}

// CheckAnswer grades one question of a reading/listening activity. Answer keys
// live only in the config blob; nothing is returned until the caller commits.
func (s *lessonActivityService) CheckAnswer(ctx context.Context, userID, id, attemptID string, questionIndex int, key string) (*responses.CheckResult, error) {
	m, err := s.loadActivity(ctx, id)
	if err != nil {
		return nil, err
	}
	questions, err := activityconfig.QuestionsFor(m.Type, m.Config)
	if errors.Is(err, activityconfig.ErrNotCheckable) {
		return nil, common.UnprocessableEntity("activity is not checkable")
	}
	if err != nil {
		logger.Report(ctx, "check config failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	if questionIndex < 0 || questionIndex >= len(questions) {
		return nil, common.BadRequest("question index out of range")
	}
	q := questions[questionIndex]
	correct := strings.EqualFold(strings.TrimSpace(key), strings.TrimSpace(q.AnswerKey))
	outcome := QuestionOutcome{Index: questionIndex, Key: key, Correct: correct}
	if _, err := s.AttachCheckOutcome(ctx, userID, attemptID, id, enums.AttemptType(m.Type), len(questions), outcome); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "activity checked", "id", id, "questionIndex", questionIndex, "correct", correct)
	return &responses.CheckResult{Correct: correct, CorrectKey: q.AnswerKey, Explanation: q.Explanation}, nil
}

// AttachCheckOutcome merges one graded question into the part entry.
func (s *lessonActivityService) AttachCheckOutcome(
	ctx context.Context, userID, attemptID, activityID string,
	partType enums.AttemptType, totalQuestions int, outcome QuestionOutcome,
) (*models.Attempt, error) {
	m, err := s.loadOwnedAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	parts := decodePartMap(m)
	entry := parts[activityID]
	var detail CheckPartDetail
	if entry.Detail != nil {
		if raw, merr := json.Marshal(entry.Detail); merr == nil {
			_ = json.Unmarshal(raw, &detail)
		}
	}
	merged := false
	for i, o := range detail.Outcomes {
		if o.Index == outcome.Index {
			detail.Outcomes[i] = outcome
			merged = true
		}
	}
	if !merged {
		detail.Outcomes = append(detail.Outcomes, outcome)
	}
	correct := 0
	for _, o := range detail.Outcomes {
		if o.Correct {
			correct++
		}
	}
	status := PartStatusInProgress
	if totalQuestions > 0 && len(detail.Outcomes) >= totalQuestions {
		status = PartStatusScored
	}
	score := 0.0
	if totalQuestions > 0 {
		score = float64(correct) / float64(totalQuestions) * 100
	}
	parts[activityID] = PartEntry{Type: partType, Status: status, Score: score, Detail: detail}
	return s.attachWithMap(ctx, m, parts)
}

// AttachPronounceItem merges one scored item (latest wins) into the part entry.
func (s *lessonActivityService) AttachPronounceItem(ctx context.Context, userID, attemptID, activityID string, itemIndex, totalItems int, detail PronounceItemDetail) (*models.Attempt, error) {
	m, err := s.loadOwnedAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	return s.mergePronounceItem(ctx, m, activityID, itemIndex, totalItems, detail)
}

// mergePronounceItem merges one item into an already-loaded attempt.
func (s *lessonActivityService) mergePronounceItem(ctx context.Context, m *models.Attempt, activityID string, itemIndex, totalItems int, detail PronounceItemDetail) (*models.Attempt, error) {
	parts := decodePartMap(m)
	entry := parts[activityID]
	var part PronouncePartDetail
	if entry.Detail != nil {
		if raw, merr := json.Marshal(entry.Detail); merr == nil {
			part = ParsePronounceDetail(raw)
		}
	}
	if part.Items == nil {
		part.Items = map[string]PronounceItemDetail{}
	}
	part.Items[strconv.Itoa(itemIndex)] = detail
	sum := 0.0
	for _, v := range part.Items {
		sum += v.Score
	}
	status := PartStatusInProgress
	if totalItems > 0 && len(part.Items) >= totalItems {
		status = PartStatusScored
	}
	score := 0.0
	if totalItems > 0 {
		score = sum / float64(totalItems)
	}
	parts[activityID] = PartEntry{Type: enums.AttemptTypeSpeaking, Status: status, Score: score, Detail: part}
	return s.attachWithMap(ctx, m, parts)
}

// AttachPronounceItemUnavailable records that the scorer failed for this
// activity: the part exists (so the attempt can finalize), carries any
// previously scored items, and is marked for the UI's retry hint. It proves
// ownership without requiring open status so a retry after a fallback
// finalize can overwrite the part.
func (s *lessonActivityService) AttachPronounceItemUnavailable(ctx context.Context, userID, attemptID, activityID string) (*models.Attempt, error) {
	m, err := s.loadRetryableAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	return s.mergePronounceUnavailable(ctx, m, activityID)
}

// mergePronounceUnavailable merges an ai_unavailable marker into an
// already-loaded attempt, preserving previously scored items for the retry.
func (s *lessonActivityService) mergePronounceUnavailable(ctx context.Context, m *models.Attempt, activityID string) (*models.Attempt, error) {
	parts := decodePartMap(m)
	entry := parts[activityID]
	var detail PronouncePartDetail
	if entry.Detail != nil {
		if raw, merr := json.Marshal(entry.Detail); merr == nil {
			detail = ParsePronounceDetail(raw)
		}
	}
	parts[activityID] = PartEntry{Type: enums.AttemptTypeSpeaking, Status: PartStatusAIUnavailable, Score: 0, Detail: detail}
	return s.attachWithMap(ctx, m, parts)
}

// Pronounce scores one read-aloud attempt. It resolves the reference text
// from the speaking config and delegates scoring to the shared scorer. Errors
// are gated once here, before both the response and the persisted detail.
func (s *lessonActivityService) Pronounce(ctx context.Context, userID, id, attemptID string, itemIndex int, audio []byte, mime string) (*responses.PronunciationResult, error) {
	m, err := s.loadActivity(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Type != enums.ActivityTypeSpeaking {
		return nil, common.UnprocessableEntity("activity is not a speaking exercise")
	}
	cfg, perr := activityconfig.ParseSpeakingConfig(m.Config)
	if perr != nil {
		logger.Report(ctx, "pronounce config failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	if itemIndex < 0 || itemIndex >= len(cfg.Items) {
		return nil, common.BadRequest("item index out of range")
	}
	am, err := s.loadRetryableAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	if !s.inflight.acquire(userID) {
		return nil, common.TooManyRequests("pronunciation scoring is busy").WithCode(common.CodeRateLimited)
	}
	defer s.inflight.release(userID)
	reference := cfg.Items[itemIndex].Text
	out, err := s.scorer.Score(ctx, reference, audio, mime)
	if err != nil {
		// Completion-critical AI (spec §3.3): attach a fallback part so the
		// lesson can still finalize, and return a retryable 503. The part
		// carries the previously scored items so a retry merges over it.
		// The attempt is already loaded, so the merge reuses it (no reload).
		if _, aerr := s.mergePronounceUnavailable(ctx, am, id); aerr != nil {
			return nil, aerr
		}
		logger.Report(ctx, "pronounce scorer failed", common.ServiceUnavailable("pronunciation unavailable").WithCode(common.CodeAIUnavailable),
			"activityID", id, "reason", err.Error())
		return nil, common.ServiceUnavailable("pronunciation unavailable").WithCode(common.CodeAIUnavailable)
	}
	total := len(out.Errors)
	out.Errors = pronunciation.GateErrors(out.Errors)
	var dto responses.PronunciationResult
	if utils.Map(&dto, out) != nil {
		logger.Report(ctx, "pronounce map failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	dto.TotalErrors = total
	detail := newPronounceItemDetail(out, reference, total)
	detail.Result = &dto
	if _, err := s.mergePronounceItem(ctx, am, id, itemIndex, len(cfg.Items), detail); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "pronunciation scored", "activityID", id, "score", dto.Score, "errors", len(dto.Errors), "totalErrors", total)
	return &dto, nil
}

// Respeak scores one targeted repeat against a caller-supplied reference.
// Practice only: nothing is persisted and no attempt row is created.
func (s *lessonActivityService) Respeak(ctx context.Context, expectedText string, audio []byte, mime string) (*responses.RespeakResponse, error) {
	trimmed := strings.TrimSpace(expectedText)
	if trimmed == "" {
		return nil, common.BadRequest("expectedText is required")
	}
	if len([]rune(trimmed)) > 120 {
		return nil, common.BadRequest("expectedText is too long")
	}
	out, err := s.scorer.Score(ctx, trimmed, audio, mime)
	if err != nil {
		return nil, err
	}
	total := len(out.Errors)
	out.Errors = pronunciation.GateErrors(out.Errors)
	var dto responses.RespeakResponse
	if utils.Map(&dto, out) != nil {
		logger.Report(ctx, "respeak map failed", common.Internal())
		return nil, common.Internal()
	}
	dto.TotalErrors = total
	if len(out.Errors) > 0 {
		dto.Tip = pronunciation.CoachingTip(out.Errors[0].Expected, out.Errors[0].Heard)
	}
	slog.InfoContext(ctx, "respeak scored", "score", dto.Score, "errors", len(dto.Errors), "totalErrors", total)
	return &dto, nil
}

// ScoreWriting grades one writing part with a stateless LLM call and attaches
// the result to the lesson attempt. Completion-critical AI (spec §3.3): an
// LLM or shape failure still attaches an ai_unavailable part (so the lesson
// finalizes) and returns a retryable 503; a later retry overwrites the part.
func (s *lessonActivityService) ScoreWriting(ctx context.Context, userID, id, attemptID, text, language string) (*responses.WritingScoreResponse, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, common.BadRequest("text is required")
	}
	words := countWords(trimmed)
	if words > maxWritingWords {
		return nil, common.New(http.StatusRequestEntityTooLarge, "text too long")
	}
	languageName, ok := llm.ExplanationLanguage(language)
	if !ok {
		return nil, common.BadRequest("unsupported language")
	}
	m, err := s.loadActivity(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Type != enums.ActivityTypeWriting {
		return nil, common.UnprocessableEntity("activity is not a writing exercise")
	}
	cfg, perr := activityconfig.ParseWritingConfig(m.Config)
	if perr != nil {
		logger.Report(ctx, "writing config failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	am, err := s.loadRetryableAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	rawHash := sha256.Sum256([]byte(trimmed))
	hash := hex.EncodeToString(rawHash[:])
	// The prompt hash includes the text, language and activity config, so a
	// prompt or config change invalidates the cached score instead of serving
	// an answer produced by the previous brief.
	prompt := prompts.BuildWritingScorePrompt(cfg, trimmed, words, languageName)
	promptDigest := sha256.Sum256([]byte(prompt))
	promptHash := hex.EncodeToString(promptDigest[:])
	parts := decodePartMap(am)
	if entry, ok := parts[id]; ok && entry.Status == PartStatusScored {
		if stored, ok := decodeWritingDetail(entry); ok &&
			stored.RawHash == hash &&
			stored.Language == llm.LanguageKey(languageName) &&
			stored.PromptHash == promptHash {
			slog.InfoContext(ctx, "writing score cache hit", "activityID", id, "attemptID", attemptID)
			return s.writingResponse(ctx, stored, am, coverageScore(stored.Feedback.Task.Verdicts), cfg, id)
		}
	}
	if !s.writing.allow(userID, time.Now()) {
		return nil, common.TooManyRequests("too many writing scores, retry shortly").WithCode(common.CodeRateLimited)
	}
	var out schemas.WritingFeedback
	if err := s.llm.CompleteStructured(ctx, []llm.Message{{Role: "user", Content: prompt}}, &out, schemas.WritingFeedbackSchemaName, schemas.WritingFeedbackSchema); err != nil {
		if _, aerr := s.mergeWritingUnavailable(ctx, am, id); aerr != nil {
			return nil, aerr
		}
		logger.Report(ctx, "writing score engine call failed",
			common.ServiceUnavailable("scoring unavailable").WithCode(common.CodeAIUnavailable), "activityID", id)
		return nil, common.ServiceUnavailable("scoring unavailable").WithCode(common.CodeAIUnavailable)
	}
	scored, verr := schemas.NormalizeWritingFeedback(out, trimmed, len(cfg.Checklist))
	if verr != nil {
		if _, aerr := s.mergeWritingUnavailable(ctx, am, id); aerr != nil {
			return nil, aerr
		}
		logger.Report(ctx, "writing score rejected",
			common.ServiceUnavailable("scoring unavailable").WithCode(common.CodeAIUnavailable), "activityID", id, "reason", verr.Error())
		return nil, common.ServiceUnavailable("scoring unavailable").WithCode(common.CodeAIUnavailable)
	}
	score := coverageScore(scored.Task.Verdicts)
	detail := WritingPartDetail{
		Feedback: scored, RawHash: hash, WordCount: words, RawText: trimmed,
		Language: llm.LanguageKey(languageName), PromptHash: promptHash,
		ScoredAt: time.Now().UTC().Format(time.RFC3339),
	}
	if prev, ok := parts[id]; ok {
		if prevDetail, ok := decodeWritingDetail(prev); ok {
			if prev.Status == PartStatusScored && prevDetail.RawHash != "" {
				detail.Tries = prevDetail.withTry()
			} else {
				detail.Tries = prevDetail.Tries
			}
		}
	}
	parts[id] = PartEntry{Type: enums.AttemptTypeWriting, Status: PartStatusScored, Score: score, Detail: detail}
	attached, err := s.attachWithMap(ctx, am, parts)
	if err != nil {
		return nil, err
	}
	return s.writingResponse(ctx, detail, attached, score, cfg, id)
}

// writingResponse assembles the wire DTO from a stored or freshly scored
// detail. Both paths share it so the shapes cannot drift.
func (s *lessonActivityService) writingResponse(ctx context.Context, detail WritingPartDetail, am *models.Attempt, score float64, cfg activityconfig.WritingConfig, id string) (*responses.WritingScoreResponse, error) {
	dto, err := writingScoreResponse(detail, am, score, cfg)
	if err != nil {
		logger.Report(ctx, "writing map failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	slog.InfoContext(ctx, "writing score resolved", "activityID", id, "score", score)
	return dto, nil
}

// writingScoreResponse is the pure mapper behind writingResponse; the state
// read path reuses it without emitting the score-resolved log line.
func writingScoreResponse(detail WritingPartDetail, am *models.Attempt, score float64, cfg activityconfig.WritingConfig) (*responses.WritingScoreResponse, error) {
	var dto responses.WritingScoreResponse
	if err := utils.Map(&dto, detail.Feedback); err != nil {
		return nil, err
	}
	dto.Summary = responses.ScoreSummary{
		PointsCovered: countCovered(detail.Feedback.Task.Verdicts),
		PointsTotal:   len(detail.Feedback.Task.Verdicts),
		Score:         score,
		WordCount:     detail.WordCount,
		MinWords:      cfg.MinWords,
		MaxWords:      cfg.MaxWords,
	}
	dto.Language = llm.LanguageKey(detail.Language)
	dto.Attempt = responses.AttemptSummary{ID: am.ID, Status: string(am.Status), Score: am.Score}
	return &dto, nil
}

// writingTryResponse maps one archived try, computing its summary from the
// stored feedback with the activity's current word window.
func writingTryResponse(try WritingTryDetail, cfg activityconfig.WritingConfig) (*responses.WritingTry, error) {
	var dto responses.WritingTry
	if err := utils.Map(&dto, try.Feedback); err != nil {
		return nil, err
	}
	dto.Summary = responses.ScoreSummary{
		PointsCovered: countCovered(try.Feedback.Task.Verdicts),
		PointsTotal:   len(try.Feedback.Task.Verdicts),
		Score:         coverageScore(try.Feedback.Task.Verdicts),
		WordCount:     try.WordCount,
		MinWords:      cfg.MinWords,
		MaxWords:      cfg.MaxWords,
	}
	dto.Text = try.RawText
	dto.ScoredAt = try.ScoredAt
	dto.ID = try.ID
	return &dto, nil
}

// decodeWritingDetail unmarshals a stored part detail. A nil or malformed
// detail reads as absent; callers that must keep the entry alive (redaction)
// skip it instead of failing the whole request.
func decodeWritingDetail(entry PartEntry) (WritingPartDetail, bool) {
	if entry.Detail == nil {
		return WritingPartDetail{}, false
	}
	raw, err := json.Marshal(entry.Detail)
	if err != nil {
		return WritingPartDetail{}, false
	}
	var detail WritingPartDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		return WritingPartDetail{}, false
	}
	return detail, true
}

// GetWritingState rehydrates one writing activity for its owner: the saved
// draft, the latest scored feedback, and the archived tries. A missing part
// is 404; an AI-unavailable part still returns its archive. Closed attempts
// are readable — the state is a receipt, not an edit.
func (s *lessonActivityService) GetWritingState(ctx context.Context, userID, id, attemptID string) (*responses.WritingStateResponse, error) {
	m, err := s.loadActivity(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Type != enums.ActivityTypeWriting {
		return nil, common.UnprocessableEntity("activity is not a writing exercise")
	}
	cfg, perr := activityconfig.ParseWritingConfig(m.Config)
	if perr != nil {
		logger.Report(ctx, "writing config failed", common.Internal(), "id", id)
		return nil, common.Internal()
	}
	am, err := s.loadRetryableAttempt(ctx, userID, attemptID)
	if err != nil {
		return nil, err
	}
	entry, ok := decodePartMap(am)[id]
	if !ok {
		return nil, common.NotFound("writing state not found")
	}
	detail, _ := decodeWritingDetail(entry)
	out := &responses.WritingStateResponse{Text: detail.RawText, Tries: []responses.WritingTry{}}
	if entry.Status == PartStatusScored {
		latest, lerr := writingScoreResponse(detail, am, coverageScore(detail.Feedback.Task.Verdicts), cfg)
		if lerr != nil {
			logger.Report(ctx, "writing state map failed", common.Internal(), "id", id)
			return nil, common.Internal()
		}
		out.Latest = latest
	}
	for _, try := range detail.Tries {
		dto, terr := writingTryResponse(try, cfg)
		if terr != nil {
			logger.Report(ctx, "writing try map failed", common.Internal(), "id", id)
			return nil, common.Internal()
		}
		out.Tries = append(out.Tries, *dto)
	}
	slog.InfoContext(ctx, "writing state loaded", "activityID", id, "attemptID", attemptID, "tries", len(out.Tries))
	return out, nil
}

// RedactWriting clears stored learner prose from every writing part on the
// attempt, current detail and archived tries alike, keeping the feedback and
// hash so aggregates still work. The attempt must be owned by the caller;
// closed attempts redact too (a delete is a delete, whatever the run state).
func (s *lessonActivityService) RedactWriting(ctx context.Context, userID, attemptID string) (*models.Attempt, error) {
	if _, err := uuid.Parse(attemptID); err != nil {
		return nil, common.BadRequest("invalid attempt id")
	}
	m, err := s.attempts.GetByID(ctx, attemptID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "redact writing load failed", appErr, "attemptID", attemptID)
		return nil, appErr
	}
	if m.UserID != userID {
		return nil, common.NotFound("attempt not found")
	}
	parts := decodePartMap(m)
	redacted := false
	for activityID, entry := range parts {
		if entry.Type != enums.AttemptTypeWriting {
			continue
		}
		detail, ok := decodeWritingDetail(entry)
		if !ok {
			continue
		}
		changed := detail.RawText != ""
		detail.RawText = ""
		for i := range detail.Tries {
			if detail.Tries[i].RawText != "" {
				detail.Tries[i].RawText = ""
				changed = true
			}
		}
		if !changed {
			continue
		}
		parts[activityID] = PartEntry{Type: entry.Type, Status: entry.Status, Score: entry.Score, Detail: detail}
		redacted = true
	}
	if m.LessonID != nil {
		activities, aerr := s.repo.ListByLesson(ctx, *m.LessonID)
		if aerr != nil {
			appErr := common.FromDBError(aerr, "lesson activity")
			logger.Report(ctx, "redact writing activities failed", appErr, "attemptID", attemptID)
			return nil, appErr
		}
		// One bulk delete for every writing part: the state rows hold drafts,
		// so they clear even when the attempt map had nothing left to redact.
		var writingActivityIDs []string
		for _, a := range activities {
			if a.Type != enums.ActivityTypeWriting {
				continue
			}
			writingActivityIDs = append(writingActivityIDs, a.ID)
		}
		if derr := s.states.DeleteByAttemptAndActivityIDs(ctx, attemptID, writingActivityIDs); derr != nil {
			appErr := common.FromDBError(derr, "attempt state")
			logger.Report(ctx, "redact writing state failed", appErr, "attemptID", attemptID)
			return nil, appErr
		}
	}
	if !redacted {
		return m, nil
	}
	encoded, err := encodePartMap(parts)
	if err != nil {
		logger.Report(ctx, "redact encode failed", common.Internal(), "attemptID", attemptID)
		return nil, common.Internal()
	}
	m.Result = encoded
	if err := s.attempts.Update(ctx, m); err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "redact save failed", appErr, "attemptID", attemptID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "writing redacted", "attemptID", attemptID)
	return m, nil
}

// validateActivityConfig parses the raw config against the shape its type
// demands, so a malformed admin-authored document never reaches the
// column (and only ever fails loudly, not silently, at check/pronounce/
// score time downstream).
func validateActivityConfig(t enums.ActivityType, raw []byte) error {
	cfg := datatypes.JSON(raw)
	var err error
	switch t {
	case enums.ActivityTypeReading:
		_, err = activityconfig.ParseReadingConfig(cfg)
	case enums.ActivityTypeListening:
		_, err = activityconfig.ParseListeningConfig(cfg)
	case enums.ActivityTypeWriting:
		_, err = activityconfig.ParseWritingConfig(cfg)
	case enums.ActivityTypeSpeaking:
		_, err = activityconfig.ParseSpeakingConfig(cfg)
	default:
		return fmt.Errorf("unknown activity type %q", t)
	}
	if err != nil {
		return fmt.Errorf("invalid config for type %q: %w", t, err)
	}
	return nil
}

// Create adds one ordered part to a lesson (admin-only, route-gated).
func (s *lessonActivityService) Create(ctx context.Context, req requests.CreateLessonActivity) (*models.LessonActivity, error) {
	if err := validateActivityConfig(req.Type, req.Config); err != nil {
		return nil, common.BadRequest(err.Error())
	}
	m := &models.LessonActivity{}
	if err := utils.Map(m, req); err != nil {
		logger.Report(ctx, "map create lesson activity failed", err)
		return nil, common.Internal()
	}
	// Config is datatypes.JSON (itself a Scanner/Valuer), so it gets the
	// same explicit []byte conversion as every other jsonb-backed field
	// instead of riding the blanket utils.Map above.
	m.Config = datatypes.JSON(req.Config)
	if err := s.repo.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "create lesson activity failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson activity created", "id", m.ID)
	return m, nil
}

func (s *lessonActivityService) Update(ctx context.Context, id string, req requests.UpdateLessonActivity) (*models.LessonActivity, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "get lesson activity for update failed", appErr, "id", id)
		return nil, appErr
	}
	effectiveType := m.Type
	if req.Type != nil {
		effectiveType = *req.Type
	}
	if req.Config != nil {
		if err := validateActivityConfig(effectiveType, req.Config); err != nil {
			return nil, common.BadRequest(err.Error())
		}
	}
	if err := utils.Map(m, req); err != nil {
		logger.Report(ctx, "map update lesson activity failed", err, "id", id)
		return nil, common.Internal()
	}
	if req.Config != nil {
		m.Config = datatypes.JSON(req.Config)
	}
	if err := s.repo.Update(ctx, m); err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "update lesson activity failed", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson activity updated", "id", id)
	return m, nil
}

// Delete refuses to remove an activity that an in-progress attempt still
// counts in its frozen part set (B8) — deleting it would destroy that
// run's saved progress on this part with no way back, not just shrink a
// denominator (which ActivityIDs already protects against).
func (s *lessonActivityService) Delete(ctx context.Context, id string) error {
	inProgress, err := s.attempts.CountInProgressByActivity(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "failed to check in-progress attempts before activity delete", appErr, "id", id)
		return appErr
	}
	if inProgress > 0 {
		return common.Conflict("lesson activity is in progress for a learner and cannot be deleted")
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		appErr := common.FromDeleteDBError(err, "lesson activity")
		logger.Report(ctx, "delete lesson activity failed", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "lesson activity deleted", "id", id)
	return nil
}
