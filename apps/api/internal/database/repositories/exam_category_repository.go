package repositories

import (
	"context"

	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// ExamCategoryFilter is the category-list predicate. OnlyPublished forces
// the learner scope (published counts, empty categories dropped). The public
// catalogue always sets it; only the admin listing leaves it false.
type ExamCategoryFilter struct {
	Type          enums.ExamType
	OnlyPublished bool
}

type ExamCategoryRepository interface {
	Create(ctx context.Context, category *models.ExamCategory) error
	Update(ctx context.Context, category *models.ExamCategory) error
	Delete(ctx context.Context, id string) error
	CountTests(ctx context.Context, id string) (int64, error)
	// List returns categories with live test counts in filter scope. With
	// OnlyPublished set, counts cover published tests only and categories
	// with none are dropped, so the hub never advertises drafts the detail
	// list then hides; unscoped callers keep every category and its total.
	List(ctx context.Context, f ExamCategoryFilter) ([]*models.ExamCategoryCatalog, error)
	GetByID(ctx context.Context, id string) (*models.ExamCategory, error)
	// GetBySlug backs the folder-import flow (ImportTOEICLocal): find an
	// existing category to import into, or gorm.ErrRecordNotFound so the
	// caller knows to create one instead.
	GetBySlug(ctx context.Context, slug string) (*models.ExamCategory, error)
}

type examCategoryRepository struct{ db *gorm.DB }

func NewExamCategoryRepository(db *gorm.DB) ExamCategoryRepository {
	return &examCategoryRepository{db: db}
}

func (r *examCategoryRepository) Create(ctx context.Context, category *models.ExamCategory) error {
	return r.db.WithContext(ctx).Create(category).Error
}

func (r *examCategoryRepository) Update(ctx context.Context, category *models.ExamCategory) error {
	parsed, err := parseID(category.ID, "categoryId")
	if err != nil {
		return err
	}
	res := r.db.WithContext(ctx).Model(&models.ExamCategory{}).
		Where("id = ?", parsed).
		Updates(map[string]any{
			"slug":     category.Slug,
			"title":    category.Title,
			"sub_type": category.SubType,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *examCategoryRepository) Delete(ctx context.Context, id string) error {
	parsed, err := parseID(id, "categoryId")
	if err != nil {
		return err
	}
	res := r.db.WithContext(ctx).Delete(&models.ExamCategory{}, "id = ?", parsed)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *examCategoryRepository) CountTests(ctx context.Context, id string) (int64, error) {
	parsed, err := parseID(id, "categoryId")
	if err != nil {
		return 0, err
	}
	var count int64
	if err := r.db.WithContext(ctx).Model(&models.ExamTest{}).Where("category_id = ?", parsed).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *examCategoryRepository) List(ctx context.Context, f ExamCategoryFilter) ([]*models.ExamCategoryCatalog, error) {
	var categories []*models.ExamCategoryCatalog
	query := r.catalogQuery(ctx, f.OnlyPublished)
	if f.Type != "" {
		query = query.Where("type = ?", f.Type)
	}
	if err := query.Order("title ASC").Order("id ASC").Find(&categories).Error; err != nil {
		return nil, err
	}
	if f.OnlyPublished {
		visible := categories[:0]
		for _, c := range categories {
			if c.TestsCount > 0 {
				visible = append(visible, c)
			}
		}
		categories = visible
	}
	return categories, nil
}

func (r *examCategoryRepository) GetByID(ctx context.Context, id string) (*models.ExamCategory, error) {
	parsed, err := parseID(id, "categoryId")
	if err != nil {
		return nil, err
	}
	var category models.ExamCategory
	if err := r.db.WithContext(ctx).First(&category, "exam_categories.id = ?", parsed).Error; err != nil {
		return nil, err
	}
	return &category, nil
}

func (r *examCategoryRepository) GetBySlug(ctx context.Context, slug string) (*models.ExamCategory, error) {
	var category models.ExamCategory
	if err := r.db.WithContext(ctx).First(&category, "slug = ?", slug).Error; err != nil {
		return nil, err
	}
	return &category, nil
}

// Correlated aggregates preserve one category per row, including empty ones
// (List drops those under OnlyPublished). The tests_count predicate mirrors
// the learner list scope in ExamTestRepository: published only when scoped,
// total otherwise.
func (r *examCategoryRepository) catalogQuery(ctx context.Context, onlyPublished bool) *gorm.DB {
	return r.db.WithContext(ctx).Select(`exam_categories.*,
		(SELECT count(*) FROM exam_tests t WHERE t.category_id = exam_categories.id AND (? OR t.status = ?)) AS tests_count,
		(SELECT count(*) FROM attempts a JOIN exam_tests t ON t.id = a.exam_test_id
		 WHERE t.category_id = exam_categories.id AND a.type = 'exam') AS attempts_count`, !onlyPublished, enums.PublishStatusPublished)
}
