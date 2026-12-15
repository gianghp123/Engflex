package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WordGameProgressRepository is the DB access layer for word_game_progress.
// Get returns gorm.ErrRecordNotFound when the user has not attempted the
// chapter yet — "not found means zero state" is a service decision.
type WordGameProgressRepository interface {
	ListByUser(ctx context.Context, userID string) ([]*models.WordGameProgress, error)
	Get(ctx context.Context, userID string, order int) (*models.WordGameProgress, error)
	GetForUpdate(ctx context.Context, userID string, order int) (*models.WordGameProgress, error)
	Save(ctx context.Context, p *models.WordGameProgress) error
	WithTx(tx *gorm.DB) WordGameProgressRepository
}

type wordGameProgressRepository struct {
	db *gorm.DB
}

func NewWordGameProgressRepository(db *gorm.DB) WordGameProgressRepository {
	return &wordGameProgressRepository{db: db}
}

func (r *wordGameProgressRepository) WithTx(tx *gorm.DB) WordGameProgressRepository {
	return &wordGameProgressRepository{db: tx}
}

func (r *wordGameProgressRepository) ListByUser(ctx context.Context, userID string) ([]*models.WordGameProgress, error) {
	var out []*models.WordGameProgress
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("chapter_order ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *wordGameProgressRepository) Get(ctx context.Context, userID string, order int) (*models.WordGameProgress, error) {
	var m models.WordGameProgress
	if err := r.db.WithContext(ctx).First(&m, "user_id = ? AND chapter_order = ?", userID, order).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *wordGameProgressRepository) GetForUpdate(ctx context.Context, userID string, order int) (*models.WordGameProgress, error) {
	var m models.WordGameProgress
	if err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&m, "user_id = ? AND chapter_order = ?", userID, order).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *wordGameProgressRepository) Save(ctx context.Context, p *models.WordGameProgress) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "chapter_order"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"run_attempts", "run_correct", "run_score_sum", "run_best_score",
			"stars", "best_avg_score", "best_score", "total_attempts",
			"first_passed_at", "last_passed_at", "updated_at",
		}),
	}).Create(p).Error
}
