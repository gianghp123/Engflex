package repositories

import (
	"context"
	"engflex-api/internal/database/models"

	"engflex-api/internal/common/enums"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VideoExerciseFilter narrows List/Count. OnlyPublished keeps draft
// exercises out of non-admin pages (filtered before LIMIT/OFFSET so pages
// and counts agree); Search/CategoryID/CEFRLevel are all optional.
type VideoExerciseFilter struct {
	Search        string
	CategoryID    string
	CEFRLevel     string
	Status        enums.PublishStatus
	OnlyPublished bool
	Limit         int
	Offset        int
}

// List/Count take a filter so draft exercises never leak into a non-admin
// page. GetByID/GetDetail stay unfiltered; the service decides visibility
// for a single fetch, same as vocabulary items/decks.
type VideoExerciseRepository interface {
	List(ctx context.Context, f VideoExerciseFilter) ([]*models.VideoExercise, error)
	GetByID(ctx context.Context, id string) (*models.VideoExercise, error)
	GetByIDForUpdate(ctx context.Context, id string) (*models.VideoExercise, error)
	// GetDetail returns the exercise with its category (one join) and its
	// transcripts (second query, ordered by sequence) attached.
	GetDetail(ctx context.Context, id string) (*models.VideoExercise, error)
	// GetDetailBySlug returns the exercise with its category and transcripts
	// attached, keyed on the unique slug instead of the uuid. The second query
	// keys on the row's own uuid, so the text slug never meets a uuid column.
	GetDetailBySlug(ctx context.Context, slug string) (*models.VideoExercise, error)
	Create(ctx context.Context, lesson *models.VideoExercise) error
	Update(ctx context.Context, lesson *models.VideoExercise) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context, f VideoExerciseFilter) (int64, error)
	WithTx(tx *gorm.DB) VideoExerciseRepository
}

type videoExerciseRepository struct {
	db *gorm.DB
}

func NewVideoExerciseRepository(db *gorm.DB) VideoExerciseRepository {
	return &videoExerciseRepository{db: db}
}
func (r *videoExerciseRepository) WithTx(tx *gorm.DB) VideoExerciseRepository {
	return &videoExerciseRepository{db: tx}
}

func applyVideoExerciseFilters(db *gorm.DB, f VideoExerciseFilter) *gorm.DB {
	if f.OnlyPublished {
		db = db.Where("status = ?", enums.PublishStatusPublished)
	} else if f.Status != "" {
		db = db.Where("status = ?", f.Status)
	}
	if f.Search != "" {
		like := "%" + f.Search + "%"
		db = db.Where("title ILIKE ? OR description ILIKE ?", like, like)
	}
	if f.CategoryID != "" {
		db = db.Where("category_id = ?", f.CategoryID)
	}
	if f.CEFRLevel != "" {
		db = db.Where("cefr_level = ?", f.CEFRLevel)
	}
	return db
}

func (r *videoExerciseRepository) List(ctx context.Context, f VideoExerciseFilter) ([]*models.VideoExercise, error) {
	lessons := make([]*models.VideoExercise, 0)
	// Category rides a belongs-to join: one row per video, so Limit/Offset on
	// the base table stay exact. The order key is table-qualified:
	// video_categories also carries id, and a bare `id` would read ambiguous.
	query := applyVideoExerciseFilters(r.db.WithContext(ctx).Joins("Category"), f).Order("video_exercises.id asc")
	if f.Limit > 0 {
		query = query.Limit(f.Limit).Offset(f.Offset)
	}
	err := query.Find(&lessons).Error
	if err != nil {
		return nil, err
	}
	return lessons, nil
}

func (r *videoExerciseRepository) GetByID(ctx context.Context, id string) (*models.VideoExercise, error) {
	var lesson models.VideoExercise
	_, err := parseID(id, "id")
	if err != nil {
		return nil, err
	}
	err = r.db.WithContext(ctx).First(&lesson, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &lesson, nil
}

func (r *videoExerciseRepository) GetByIDForUpdate(ctx context.Context, id string) (*models.VideoExercise, error) {
	var video models.VideoExercise
	if err := r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&video, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &video, nil
}

// GetDetail returns one exercise with its category joined in a single
// round trip and its transcripts attached from a second query ordered by
// sequence. Transcripts stay out of the join: a has-many join would
// cartesian-duplicate the parent and break pagination.
func (r *videoExerciseRepository) GetDetail(ctx context.Context, id string) (*models.VideoExercise, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var lesson models.VideoExercise
	if err := r.db.WithContext(ctx).Joins("Category").First(&lesson, "video_exercises.id = ?", id).Error; err != nil {
		return nil, err
	}
	transcripts := make([]*models.VideoTranscript, 0)
	if err := r.db.WithContext(ctx).
		Where("video_exercise_id = ?", id).
		Order("sequence asc").
		Find(&transcripts).Error; err != nil {
		return nil, err
	}
	lesson.Transcripts = transcripts
	return &lesson, nil
}

func (r *videoExerciseRepository) GetDetailBySlug(ctx context.Context, slug string) (*models.VideoExercise, error) {
	var lesson models.VideoExercise
	if err := r.db.WithContext(ctx).Joins("Category").First(&lesson, "video_exercises.slug = ?", slug).Error; err != nil {
		return nil, err
	}
	transcripts := make([]*models.VideoTranscript, 0)
	if err := r.db.WithContext(ctx).
		Where("video_exercise_id = ?", lesson.ID).
		Order("sequence asc").
		Find(&transcripts).Error; err != nil {
		return nil, err
	}
	lesson.Transcripts = transcripts
	return &lesson, nil
}

func (r *videoExerciseRepository) Create(ctx context.Context, lesson *models.VideoExercise) error {
	return r.db.WithContext(ctx).Create(lesson).Error
}

func (r *videoExerciseRepository) Update(ctx context.Context, lesson *models.VideoExercise) error {
	result := r.db.WithContext(ctx).Save(lesson)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *videoExerciseRepository) Delete(ctx context.Context, id string) error {
	_, err := parseID(id, "id")
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.VideoExercise{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *videoExerciseRepository) Count(ctx context.Context, f VideoExerciseFilter) (int64, error) {
	var count int64
	query := applyVideoExerciseFilters(r.db.WithContext(ctx).Model(&models.VideoExercise{}), f)
	err := query.Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}
