package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserSettingsRepository is the DB access layer for the central per-user
// settings row (profiles-owned table, read cross-module by the vocabulary
// review service for its daily caps).
type UserSettingsRepository interface {
	// Get returns the row or gorm.ErrRecordNotFound when absent — defaults
	// are a service decision, not a repository one.
	Get(ctx context.Context, userID string) (*models.UserSettings, error)
	Upsert(ctx context.Context, s *models.UserSettings) error
}

type userSettingsRepository struct {
	db *gorm.DB
}

// NewUserSettingsRepository builds the repository over the shared DB handle.
func NewUserSettingsRepository(db *gorm.DB) UserSettingsRepository {
	return &userSettingsRepository{db: db}
}

func (r *userSettingsRepository) Get(ctx context.Context, userID string) (*models.UserSettings, error) {
	var m models.UserSettings
	if err := r.db.WithContext(ctx).First(&m, "user_id = ?", userID).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *userSettingsRepository) Upsert(ctx context.Context, s *models.UserSettings) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"new_per_day":       gorm.Expr("EXCLUDED.new_per_day"),
			"reviews_per_day":   gorm.Expr("EXCLUDED.reviews_per_day"),
			"request_retention": gorm.Expr("EXCLUDED.request_retention"),
			"maximum_interval":  gorm.Expr("EXCLUDED.maximum_interval"),
			"updated_at":        gorm.Expr("EXCLUDED.updated_at"),
		}),
	}).Create(s).Error
}
