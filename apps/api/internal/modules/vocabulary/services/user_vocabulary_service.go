package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/utils"
)

// UserVocabularyService owns per-user word state.
type UserVocabularyService interface {
	ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, int64, error)
	Save(ctx context.Context, userID string, req requests.SaveUserVocabulary) (*models.UserVocabulary, error)
	Unsave(ctx context.Context, userID, itemID string) error
	UpdateNote(ctx context.Context, userID, itemID string, note *string) error
}

type userVocabularyService struct {
	repo  repositories.UserVocabularyRepository
	items repositories.VocabularyItemRepository
}

// NewUserVocabularyService builds the service over both repository
// interfaces: items is needed to gate Save on the referenced item's
// publish status (SRS must never pick up a draft entry).
func NewUserVocabularyService(repo repositories.UserVocabularyRepository, items repositories.VocabularyItemRepository) UserVocabularyService {
	return &userVocabularyService{repo: repo, items: items}
}

func (s *userVocabularyService) ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, int64, error) {
	items, err := s.repo.ListByUser(ctx, userID, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "list user vocabulary failed", appErr)
		return nil, 0, appErr
	}
	// CountByUser shares the same user scope as ListByUser, so the page's
	// total and the rows it carries cannot drift.
	total, err := s.repo.CountByUser(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "count user vocabulary failed", appErr)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "user vocabulary listed", "count", len(items), "total", total)
	return items, total, nil
}

// Save stores per-user state idempotently via Upsert. SRS must only ever
// pick up published words: a draft entry is rejected here even though the
// item id itself is valid, so a half-reviewed dictionary entry can never
// reach a learner's deck through the save path.
//
// The MaxUserWords cap only applies to a genuinely new save — re-saving
// (editing the note/mastered on an already-saved word) must stay allowed
// even at the cap, or a learner at exactly 100 words could never touch their
// own existing rows again. Checked here, not left to the pagination clamp:
// a client fetching page 1 of >100 saved words would otherwise silently miss
// the overflow, the same failure mode the catalog-join bug had, just moved
// from the dictionary side to this one.
func (s *userVocabularyService) Save(ctx context.Context, userID string, req requests.SaveUserVocabulary) (*models.UserVocabulary, error) {
	item, err := s.items.GetByID(ctx, req.ItemID)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "get vocabulary item for save failed", appErr, "itemID", req.ItemID)
		return nil, appErr
	}
	if item.Status != enums.PublishStatusPublished {
		return nil, common.UnprocessableEntity("word is not published yet")
	}

	var existing *models.UserVocabulary
	existing, err = s.repo.Get(ctx, userID, req.ItemID)
	switch {
	case err == nil:
		// Already saved: re-saving (note/mastered edits) never counts
		// against the cap.
	case errors.Is(err, gorm.ErrRecordNotFound):
		total, err := s.repo.CountByUser(ctx, userID)
		if err != nil {
			appErr := common.FromDBError(err, "user vocabulary")
			logger.Report(ctx, "count user vocabulary for save cap failed", appErr)
			return nil, appErr
		}
		if total >= common.MaxUserWords {
			return nil, common.UnprocessableEntity("vocabulary limit reached")
		}
	default:
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "check existing user vocabulary for save failed", appErr)
		return nil, appErr
	}

	u := &models.UserVocabulary{UserID: userID}
	if err := utils.Map(u, req); err != nil {
		logger.Report(ctx, "map save user vocabulary failed", err)
		return nil, common.Internal()
	}
	u.SourceType = enums.VocabularySource(req.SourceType)
	if existing != nil {
		// Preserve the schedule and FSRS state; the request only edits what
		// it names. The review loop owns these fields — Save never advances
		// or resets them.
		u.SRSDueAt = existing.SRSDueAt
		u.State = existing.State
		u.Stability = existing.Stability
		u.Difficulty = existing.Difficulty
		u.Reps = existing.Reps
		u.Lapses = existing.Lapses
		u.RemainingSteps = existing.RemainingSteps
		u.LastReviewedAt = existing.LastReviewedAt
	} else {
		now := time.Now().UTC()
		u.SRSDueAt = &now
		u.State = enums.CardStateNew
	}
	if err := s.repo.Upsert(ctx, u); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "save user vocabulary failed", appErr)
		return nil, appErr
	}
	got, err := s.repo.Get(ctx, userID, req.ItemID)
	if err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "read saved user vocabulary failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "user vocabulary saved", "itemID", req.ItemID)
	return got, nil
}

func (s *userVocabularyService) Unsave(ctx context.Context, userID, itemID string) error {
	if err := s.repo.Delete(ctx, userID, itemID); err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "unsave user vocabulary failed", appErr)
		return appErr
	}
	slog.InfoContext(ctx, "user vocabulary unsaved", "itemID", itemID)
	return nil
}

func (s *userVocabularyService) UpdateNote(ctx context.Context, userID, itemID string, note *string) error {
	if err := s.repo.UpdateNote(ctx, userID, itemID, note); err != nil {
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "vocabulary note update failed", appErr, "itemID", itemID)
		return appErr
	}
	slog.InfoContext(ctx, "vocabulary note updated", "itemID", itemID)
	return nil
}
