package repositories

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// ExamTestFilter is the catalogue list predicate. OnlyPublished forces the
// learner scope; otherwise Status (admin only) narrows to one publish state.
type ExamTestFilter struct {
	Search        string
	Status        enums.PublishStatus
	Skill         enums.ExamSkill
	SubType       enums.ExamSubType
	OnlyPublished bool
	Limit         int
	Offset        int
}

type ExamTestRepository interface {
	// onlyPublished is the learner view. The public catalogue handlers always
	// pass true; only the admin listing passes false to include drafts. It is
	// a parameter rather than a role check so drafts can never leak into the
	// learner catalogue through an admin account.
	GetByID(ctx context.Context, id string, onlyPublished bool) (*models.ExamTestCatalog, error)
	GetBySlug(ctx context.Context, slug string, onlyPublished bool) (*models.ExamTestCatalog, error)
	ListByCategory(ctx context.Context, categoryID string, f ExamTestFilter) ([]*models.ExamTestCatalog, error)
	CountByCategory(ctx context.Context, categoryID string, f ExamTestFilter) (int64, error)
	GetForUpdate(ctx context.Context, id string) (*models.ExamTest, error)

	// Authoring surface, admin only.
	Create(ctx context.Context, m *models.ExamTest) error
	Update(ctx context.Context, m *models.ExamTest) error
	UpdateStatus(ctx context.Context, id string, status enums.PublishStatus) error
	Delete(ctx context.Context, id string) error
	// CountOpenAttempts guards edits to a test learners are sitting in.
	CountOpenAttempts(ctx context.Context, id string) (int64, error)

	WithTx(tx *gorm.DB) ExamTestRepository
}

type examTestRepository struct{ db *gorm.DB }

func NewExamTestRepository(db *gorm.DB) ExamTestRepository { return &examTestRepository{db: db} }
func (r *examTestRepository) WithTx(tx *gorm.DB) ExamTestRepository {
	return &examTestRepository{db: tx}
}

// publishedOnly narrows a query to the learner-visible rows.
func publishedOnly(q *gorm.DB, onlyPublished bool) *gorm.DB {
	if !onlyPublished {
		return q
	}
	return q.Where("exam_tests.status = ?", enums.PublishStatusPublished)
}

func applyExamTestFilters(q *gorm.DB, f ExamTestFilter) *gorm.DB {
	q = publishedOnly(q, f.OnlyPublished)
	if !f.OnlyPublished && f.Status != "" {
		q = q.Where("exam_tests.status = ?", f.Status)
	}
	if f.Search != "" {
		q = q.Where("exam_tests.title ILIKE ?", "%"+f.Search+"%")
	}
	if f.Skill != "" {
		q = q.Where("exam_tests.skill = ?", f.Skill)
	}
	if f.SubType != "" {
		q = q.Where("exam_tests.sub_type = ?", f.SubType)
	}
	return q
}

func (r *examTestRepository) ListByCategory(ctx context.Context, categoryID string, f ExamTestFilter) ([]*models.ExamTestCatalog, error) {
	id, err := parseID(categoryID, "categoryId")
	if err != nil {
		return nil, err
	}
	var tests []*models.ExamTestCatalog
	q := applyExamTestFilters(r.catalogQuery(ctx).Where("exam_tests.category_id = ?", id), f)
	err = q.Order("exam_tests.title ASC").Order("exam_tests.id ASC").Limit(f.Limit).Offset(f.Offset).Find(&tests).Error
	return tests, err
}

func (r *examTestRepository) CountByCategory(ctx context.Context, categoryID string, f ExamTestFilter) (int64, error) {
	id, err := parseID(categoryID, "categoryId")
	if err != nil {
		return 0, err
	}
	var count int64
	q := r.db.WithContext(ctx).Model(&models.ExamTest{}).Where("exam_tests.category_id = ?", id)
	err = applyExamTestFilters(q, f).Count(&count).Error
	return count, err
}

func (r *examTestRepository) GetByID(ctx context.Context, id string, onlyPublished bool) (*models.ExamTestCatalog, error) {
	parsed, err := parseID(id, "testId")
	if err != nil {
		return nil, err
	}
	var test models.ExamTestCatalog
	q := publishedOnly(r.catalogQuery(ctx).Joins("Category"), onlyPublished)
	if err := q.First(&test, "exam_tests.id = ?", parsed).Error; err != nil {
		return nil, err
	}
	return &test, nil
}

func (r *examTestRepository) GetBySlug(ctx context.Context, slug string, onlyPublished bool) (*models.ExamTestCatalog, error) {
	var test models.ExamTestCatalog
	q := publishedOnly(r.catalogQuery(ctx).Joins("Category"), onlyPublished)
	if err := q.First(&test, "exam_tests.slug = ?", slug).Error; err != nil {
		return nil, err
	}
	return &test, nil
}

func (r *examTestRepository) Create(ctx context.Context, m *models.ExamTest) error {
	return r.db.WithContext(ctx).Create(m).Error
}

// Update writes the author-editable columns only. A blanket Save would
// also push Status and Origin, letting an ordinary edit silently publish
// a draft or relabel its provenance.
func (r *examTestRepository) Update(ctx context.Context, m *models.ExamTest) error {
	parsed, err := parseID(m.ID, "testId")
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&models.ExamTest{}).
		Where("id = ?", parsed).
		Select("slug", "title", "skill", "sub_type", "content").
		Updates(m)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *examTestRepository) UpdateStatus(ctx context.Context, id string, status enums.PublishStatus) error {
	parsed, err := parseID(id, "testId")
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&models.ExamTest{}).
		Where("id = ?", parsed).
		Update("status", status)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *examTestRepository) Delete(ctx context.Context, id string) error {
	parsed, err := parseID(id, "testId")
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.ExamTest{}, "id = ?", parsed)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CountOpenAttempts counts attempts still in progress on this test.
// Rewriting the question tree under someone mid-exam would renumber or
// delete the very questions their saved answers point at.
func (r *examTestRepository) CountOpenAttempts(ctx context.Context, id string) (int64, error) {
	parsed, err := parseID(id, "testId")
	if err != nil {
		return 0, err
	}
	var count int64
	err = r.db.WithContext(ctx).Model(&models.Attempt{}).
		Where("exam_test_id = ? AND type = ? AND status = ?", parsed, enums.AttemptTypeExam, enums.AttemptStatusInProgress).
		Count(&count).Error
	return count, err
}

func (r *examTestRepository) catalogQuery(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Select(`exam_tests.*,
		(SELECT count(*) FROM attempts a WHERE a.exam_test_id = exam_tests.id AND a.type = 'exam') AS attempts_count`)
}

// GetForUpdate is called inside the start transaction; lock only the test row.
func (r *examTestRepository) GetForUpdate(ctx context.Context, id string) (*models.ExamTest, error) {
	parsed, err := parseID(id, "testId")
	if err != nil {
		return nil, err
	}
	var test models.ExamTest
	err = r.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: clause.CurrentTable}}).Joins("Category").First(&test, "exam_tests.id = ?", parsed).Error
	if err != nil {
		return nil, err
	}
	return &test, nil
}
