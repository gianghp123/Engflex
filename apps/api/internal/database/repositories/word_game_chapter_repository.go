package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// WordGameChapterRepository is the DB access layer for the seeded
// word_game_chapters table (single appended rows: 75 per world in source).
type WordGameChapterRepository interface {
	ListAll(ctx context.Context) ([]*models.WordGameChapter, error)
	ListByWorld(ctx context.Context, world int) ([]*models.WordGameChapter, error)
	GetByOrder(ctx context.Context, ord int) (*models.WordGameChapter, error)
	Count(ctx context.Context) (int64, error)
}

type wordGameChapterRepository struct {
	db *gorm.DB
}

func NewWordGameChapterRepository(db *gorm.DB) WordGameChapterRepository {
	return &wordGameChapterRepository{db: db}
}

func (r *wordGameChapterRepository) ListAll(ctx context.Context) ([]*models.WordGameChapter, error) {
	var out []*models.WordGameChapter
	if err := r.db.WithContext(ctx).Order("ord ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *wordGameChapterRepository) ListByWorld(ctx context.Context, world int) ([]*models.WordGameChapter, error) {
	var out []*models.WordGameChapter
	if err := r.db.WithContext(ctx).Where("world = ?", world).Order("ord ASC").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// GetByOrder returns one chapter with its examples attached. Two constant
// queries grouped in Go: a has-many join would cartesian the parent.
func (r *wordGameChapterRepository) GetByOrder(ctx context.Context, ord int) (*models.WordGameChapter, error) {
	var m models.WordGameChapter
	if err := r.db.WithContext(ctx).First(&m, "ord = ?", ord).Error; err != nil {
		return nil, err
	}
	var examples []*models.WordGameChapterExample
	if err := r.db.WithContext(ctx).Where("chapter_id = ?", m.ID).Order("ordinal ASC").Find(&examples).Error; err != nil {
		return nil, err
	}
	m.Examples = examples
	return &m, nil
}

func (r *wordGameChapterRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.WordGameChapter{}).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}
