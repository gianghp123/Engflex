package repositories

import (
	"context"
	"time"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// VocabularyReviewLogRepository is the read side of the review log: daily-cap
// counters and the inspector's history. Rows are only ever inserted (by
// UserVocabularyRepository.ApplyReview, in the same transaction as the card
// update), so this repository deliberately has no write methods.
type VocabularyReviewLogRepository interface {
	// CountByUserSince counts the grades the learner committed since a
	// moment (the study-day start): the reviews_per_day usage.
	CountByUserSince(ctx context.Context, userID string, since time.Time) (int64, error)
	// CountNewIntroducedSince counts grades whose state_before was 'new':
	// how many fresh words the day's new_per_day budget has already spent.
	CountNewIntroducedSince(ctx context.Context, userID string, since time.Time) (int64, error)
	ListByItem(ctx context.Context, userID, itemID string, limit, offset int) ([]*models.VocabularyReviewLog, error)
	CountByItem(ctx context.Context, userID, itemID string) (int64, error)
	WithTx(tx *gorm.DB) VocabularyReviewLogRepository
}

type vocabularyReviewLogRepository struct {
	db *gorm.DB
}

// NewVocabularyReviewLogRepository builds the repository over the shared DB handle.
func NewVocabularyReviewLogRepository(db *gorm.DB) VocabularyReviewLogRepository {
	return &vocabularyReviewLogRepository{db: db}
}

func (r *vocabularyReviewLogRepository) WithTx(tx *gorm.DB) VocabularyReviewLogRepository {
	return &vocabularyReviewLogRepository{db: tx}
}

func (r *vocabularyReviewLogRepository) CountByUserSince(ctx context.Context, userID string, since time.Time) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).
		Model(&models.VocabularyReviewLog{}).
		Where("user_id = ? AND reviewed_at >= ?", userID, since).
		Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *vocabularyReviewLogRepository) CountNewIntroducedSince(ctx context.Context, userID string, since time.Time) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).
		Model(&models.VocabularyReviewLog{}).
		Where("user_id = ? AND state_before = ? AND reviewed_at >= ?", userID, enums.CardStateNew, since).
		Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// ListByItem is the inspector's history: the CALLER's grades for one item,
// newest first.
func (r *vocabularyReviewLogRepository) ListByItem(ctx context.Context, userID, itemID string, limit, offset int) ([]*models.VocabularyReviewLog, error) {
	var out []*models.VocabularyReviewLog
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND item_id = ?", userID, itemID).
		Order("reviewed_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *vocabularyReviewLogRepository) CountByItem(ctx context.Context, userID, itemID string) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).
		Model(&models.VocabularyReviewLog{}).
		Where("user_id = ? AND item_id = ?", userID, itemID).
		Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}
