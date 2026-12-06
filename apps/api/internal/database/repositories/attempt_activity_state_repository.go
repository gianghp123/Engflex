package repositories

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"engflex-api/internal/database/models"
)

type AttemptActivityStateRepository interface {
	ListByAttempt(ctx context.Context, attemptID string) ([]*models.AttemptActivityState, error)
	Upsert(ctx context.Context, m *models.AttemptActivityState) error
	DeleteByAttempt(ctx context.Context, attemptID string) error
	DeleteByAttemptAndActivity(ctx context.Context, attemptID, activityID string) error
	// DeleteByAttemptAndActivityIDs clears one attempt's state rows for the
	// given activities in a single statement. RedactWriting uses this (one
	// call for every writing part) instead of one delete per activity.
	DeleteByAttemptAndActivityIDs(ctx context.Context, attemptID string, activityIDs []string) error
	WithTx(tx *gorm.DB) AttemptActivityStateRepository
}

type attemptActivityStateRepository struct {
	db *gorm.DB
}

func NewAttemptActivityStateRepository(db *gorm.DB) AttemptActivityStateRepository {
	return &attemptActivityStateRepository{db: db}
}

func (r *attemptActivityStateRepository) WithTx(tx *gorm.DB) AttemptActivityStateRepository {
	return &attemptActivityStateRepository{db: tx}
}

func (r *attemptActivityStateRepository) ListByAttempt(ctx context.Context, attemptID string) ([]*models.AttemptActivityState, error) {
	out := make([]*models.AttemptActivityState, 0)
	err := r.db.WithContext(ctx).
		Where("attempt_id = ?", attemptID).
		Order("activity_id ASC").
		Find(&out).Error
	return out, err
}

// Upsert replaces one activity's entire state. Replace semantics keep the
// client simple and make JSONB merges unnecessary.
func (r *attemptActivityStateRepository) Upsert(ctx context.Context, m *models.AttemptActivityState) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "attempt_id"}, {Name: "activity_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"state":      m.State,
			"updated_at": time.Now().UTC(),
		}),
	}).Create(m).Error
}

func (r *attemptActivityStateRepository) DeleteByAttempt(ctx context.Context, attemptID string) error {
	return r.db.WithContext(ctx).
		Where("attempt_id = ?", attemptID).
		Delete(&models.AttemptActivityState{}).Error
}

func (r *attemptActivityStateRepository) DeleteByAttemptAndActivity(ctx context.Context, attemptID, activityID string) error {
	return r.db.WithContext(ctx).
		Where("attempt_id = ? AND activity_id = ?", attemptID, activityID).
		Delete(&models.AttemptActivityState{}).Error
}

func (r *attemptActivityStateRepository) DeleteByAttemptAndActivityIDs(ctx context.Context, attemptID string, activityIDs []string) error {
	if len(activityIDs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).
		Where("attempt_id = ? AND activity_id IN ?", attemptID, activityIDs).
		Delete(&models.AttemptActivityState{}).Error
}
