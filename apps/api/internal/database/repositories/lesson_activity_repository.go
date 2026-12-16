package repositories

import (
	"context"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// LessonActivityRepository is the DB access layer for the lesson_activities table.
type LessonActivityRepository interface {
	ListByLesson(ctx context.Context, lessonID string) ([]*models.LessonActivity, error)
	// ListRefsByLessonIDs returns ordered id/lesson/part/type rows for the
	// given lessons in one query (the hub summary path). It selects only the
	// summary columns; never use it where full configs are needed.
	ListRefsByLessonIDs(ctx context.Context, lessonIDs []string) ([]*models.LessonActivity, error)
	GetByID(ctx context.Context, id string) (*models.LessonActivity, error)
	// CountCheckableQuestions counts every question on a published
	// reading/listening activity. Live JSONB aggregate, not a cached column.
	CountCheckableQuestions(ctx context.Context) (int64, error)
	// CountByLesson is the admin delete-impact count: how many activities
	// would cascade-delete with this lesson.
	CountByLesson(ctx context.Context, lessonID string) (int64, error)
	Create(ctx context.Context, a *models.LessonActivity) error
	Update(ctx context.Context, a *models.LessonActivity) error
	Delete(ctx context.Context, id string) error
	WithTx(tx *gorm.DB) LessonActivityRepository
}

type lessonActivityRepository struct {
	db *gorm.DB
}

// NewLessonActivityRepository builds the repository over the shared DB handle.
func NewLessonActivityRepository(db *gorm.DB) LessonActivityRepository {
	return &lessonActivityRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *lessonActivityRepository) WithTx(tx *gorm.DB) LessonActivityRepository {
	return &lessonActivityRepository{db: tx}
}

func (r *lessonActivityRepository) ListByLesson(ctx context.Context, lessonID string) ([]*models.LessonActivity, error) {
	if _, err := parseID(lessonID, "lessonId"); err != nil {
		return nil, err
	}
	out := make([]*models.LessonActivity, 0)
	if err := r.db.WithContext(ctx).Where("lesson_id = ?", lessonID).Order("part_number asc").Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *lessonActivityRepository) CountByLesson(ctx context.Context, lessonID string) (int64, error) {
	if _, err := parseID(lessonID, "lessonId"); err != nil {
		return 0, err
	}
	var count int64
	err := r.db.WithContext(ctx).Model(&models.LessonActivity{}).Where("lesson_id = ?", lessonID).Count(&count).Error
	return count, err
}

// ListRefsByLessonIDs is the hub summary read: one query for every unit on
// the page, ordered by lesson then part. Refs-only columns — full configs
// remain detail-only via ListByLesson/GetByID.
func (r *lessonActivityRepository) ListRefsByLessonIDs(ctx context.Context, lessonIDs []string) ([]*models.LessonActivity, error) {
	out := make([]*models.LessonActivity, 0)
	if len(lessonIDs) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).
		Select("id, lesson_id, part_number, type").
		Where("lesson_id IN ?", lessonIDs).
		Order("lesson_id ASC, part_number ASC").
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *lessonActivityRepository) CountCheckableQuestions(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Raw(`
		SELECT COALESCE(SUM(jsonb_array_length(a.config->'questions')), 0)
		FROM lesson_activities a
		JOIN lessons l ON l.id = a.lesson_id
		WHERE l.status = ? AND l.deleted_at IS NULL AND a.deleted_at IS NULL AND a.type IN (?, ?)
	`, enums.PublishStatusPublished, enums.ActivityTypeReading, enums.ActivityTypeListening).Scan(&n).Error
	return n, err
}

func (r *lessonActivityRepository) GetByID(ctx context.Context, id string) (*models.LessonActivity, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.LessonActivity
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *lessonActivityRepository) Create(ctx context.Context, a *models.LessonActivity) error {
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *lessonActivityRepository) Update(ctx context.Context, a *models.LessonActivity) error {
	result := r.db.WithContext(ctx).Save(a)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *lessonActivityRepository) Delete(ctx context.Context, id string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.LessonActivity{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
