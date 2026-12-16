package repositories

import (
	"context"

	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// VideoCategoryPreviewFilter is the category-preview predicate. OnlyPublished
// forces the learner scope (published counts and previews, empty categories
// dropped); the caller derives it from the requester's role at the
// controller boundary.
type VideoCategoryPreviewFilter struct {
	PreviewK      int
	OnlyPublished bool
}

type VideoCategoryRepository interface {
	List(ctx context.Context, limit, offset int) ([]*models.VideoCategory, error)
	// ListWithPreview returns every category with its video count and up to
	// PreviewK newest videos in filter scope. Unscoped filters keep totals
	// and draft previews (admin authoring); OnlyPublished keeps published
	// only, so no draft card reaches the learner hub.
	ListWithPreview(ctx context.Context, f VideoCategoryPreviewFilter) ([]*models.VideoCategoryCatalog, error)
	GetByID(ctx context.Context, id string) (*models.VideoCategory, error)
	Create(ctx context.Context, category *models.VideoCategory) error
	Update(ctx context.Context, category *models.VideoCategory) error
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int64, error)
	WithTx(tx *gorm.DB) VideoCategoryRepository
}

type videoCategoryRepository struct {
	db *gorm.DB
}

func NewVideoCategoryRepository(db *gorm.DB) VideoCategoryRepository {
	return &videoCategoryRepository{db: db}
}
func (r *videoCategoryRepository) WithTx(tx *gorm.DB) VideoCategoryRepository {
	return &videoCategoryRepository{db: tx}
}

func (r *videoCategoryRepository) Create(ctx context.Context, category *models.VideoCategory) error {
	return r.db.WithContext(ctx).Create(category).Error
}

func (r *videoCategoryRepository) Update(ctx context.Context, category *models.VideoCategory) error {
	result := r.db.WithContext(ctx).Save(category)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *videoCategoryRepository) Delete(ctx context.Context, id string) error {
	_, err := parseID(id, "id")
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.VideoCategory{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *videoCategoryRepository) GetByID(ctx context.Context, id string) (*models.VideoCategory, error) {
	var category models.VideoCategory
	_, err := parseID(id, "id")
	if err != nil {
		return nil, err
	}
	err = r.db.WithContext(ctx).First(&category, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *videoCategoryRepository) List(ctx context.Context, limit int, offset int) ([]*models.VideoCategory, error) {
	categories := make([]*models.VideoCategory, 0)
	query := r.db.WithContext(ctx).Order("id asc")
	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}
	err := query.Find(&categories).Error
	if err != nil {
		return nil, err
	}
	return categories, nil
}

func (r *videoCategoryRepository) ListWithPreview(ctx context.Context, f VideoCategoryPreviewFilter) ([]*models.VideoCategoryCatalog, error) {
	// Null statusParam disables the predicate (unscoped); published scopes
	// the ranking itself, so the learner top-k is taken among published rows.
	var statusParam any
	if f.OnlyPublished {
		statusParam = string(enums.PublishStatusPublished)
	}
	const rankedVideoIDs = `
		SELECT ranked.id FROM (
			SELECT e.id,
				ROW_NUMBER() OVER (PARTITION BY e.category_id ORDER BY e.created_at DESC, e.id ASC) AS rn
			FROM video_exercises e
			WHERE (CAST(? AS TEXT) IS NULL OR e.status = CAST(? AS TEXT))
		) AS ranked WHERE ranked.rn <= ?`
	categories := make([]*models.VideoCategoryCatalog, 0)
	if err := r.db.WithContext(ctx).
		Select("video_categories.*, (SELECT COUNT(*) FROM video_exercises e WHERE e.category_id = video_categories.id AND (? OR e.status = ?)) AS video_count", !f.OnlyPublished, enums.PublishStatusPublished).
		Order("video_categories.name ASC").
		Find(&categories).Error; err != nil {
		return nil, err
	}
	if f.OnlyPublished {
		visible := categories[:0]
		for _, c := range categories {
			if c.VideoCount > 0 {
				visible = append(visible, c)
			}
		}
		categories = visible
	}
	if len(categories) == 0 {
		return categories, nil
	}

	ids := make([]string, 0, len(categories))
	byID := make(map[string]*models.VideoCategoryCatalog, len(categories))
	for _, c := range categories {
		ids = append(ids, c.ID)
		byID[c.ID] = c
	}

	videosQuery := r.db.WithContext(ctx).
		Where("video_exercises.category_id IN ?", ids).
		Where("video_exercises.id IN ("+rankedVideoIDs+")", statusParam, statusParam, f.PreviewK)
	if f.OnlyPublished {
		videosQuery = videosQuery.Where("video_exercises.status = ?", enums.PublishStatusPublished)
	}
	var videos []*models.VideoExercise
	if err := videosQuery.
		Order("video_exercises.created_at DESC, video_exercises.id ASC").
		Find(&videos).Error; err != nil {
		return nil, err
	}

	for _, v := range videos {
		if v.CategoryID == nil {
			continue
		}
		if c := byID[*v.CategoryID]; c != nil {
			c.Videos = append(c.Videos, v)
		}
	}
	return categories, nil
}

func (r *videoCategoryRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.VideoCategory{}).Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}
