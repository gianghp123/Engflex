package services

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/exams/ielts"
	"engflex-api/internal/exams/toeic"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/exams/dtos/requests"
)

// slugPattern matches what scripts/toeic_storage.py enforces. The slug
// becomes a path segment in media keys, so anything outside this set
// would produce objects the media forward refuses to serve.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// AuthoringService is the admin-only write side of the exam catalogue.
// Reads stay in CatalogService, which shapes content for learners and
// strips answer keys; authoring needs the raw document instead.
type AuthoringService struct {
	categories repositories.ExamCategoryRepository
	tests      repositories.ExamTestRepository
	attempts   repositories.AttemptRepository
}

func NewAuthoringService(
	categories repositories.ExamCategoryRepository,
	tests repositories.ExamTestRepository,
	attempts repositories.AttemptRepository,
) *AuthoringService {
	return &AuthoringService{categories: categories, tests: tests, attempts: attempts}
}

// validateContent runs the same parser the import scripts run through
// cmd/validate-toeic. Nothing here re-implements the rules: toeic and
// ielts ParseContent already own "7 parts, questions 1-200, no gaps,
// audio ranges non-decreasing, every asset reference resolves", and a
// second copy would drift from the importers within a release.
func validateContent(kind enums.ExamType, raw []byte) error {
	switch kind {
	case enums.ExamTypeTOEIC:
		_, err := toeic.ParseContent(raw)
		return err
	case enums.ExamTypeIELTS:
		_, err := ielts.ParseContent(raw)
		return err
	}
	return common.UnprocessableEntity("unsupported exam type")
}

// Draft is the authoring view of one test: the whole content document,
// answer keys included, plus whatever the validator currently objects to.
type Draft struct {
	Test *models.ExamTest
	// ValidationError is advisory on save and blocking on publish. A test
	// being written is expected to fail — the TOEIC validator accepts
	// nothing short of a complete 200-question exam — so saving reports
	// the problem without refusing the write.
	ValidationError string
}

func (s *AuthoringService) Get(ctx context.Context, testID string) (*Draft, error) {
	test, err := s.tests.GetByID(ctx, testID, false)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "load exam test for authoring failed", appErr, "testID", testID)
		return nil, appErr
	}
	if test.Category == nil {
		return nil, common.UnprocessableEntity("missing test category")
	}
	draft := &Draft{Test: &test.ExamTest}
	if err := validateContent(test.Category.Type, test.Content); err != nil {
		draft.ValidationError = err.Error()
	}
	return draft, nil
}

func (s *AuthoringService) Create(ctx context.Context, req requests.CreateExamTest) (*Draft, error) {
	category, err := s.categories.GetByID(ctx, req.CategoryID)
	if err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "load category for authoring failed", appErr, "categoryID", req.CategoryID)
		return nil, appErr
	}
	slug := strings.TrimSpace(req.Slug)
	if !slugPattern.MatchString(slug) {
		return nil, common.BadRequest("slug must be lowercase words separated by single hyphens")
	}

	m := &models.ExamTest{
		CategoryID: category.ID,
		// Never client-supplied. The namespace is what makes a later
		// re-import of the same Study4 source unable to collide, and a
		// CHECK constraint enforces the prefix at the database too.
		SourceKey: enums.AdminSourceKeyPrefix + uuid.NewString(),
		Origin:    enums.ExamOriginAdmin,
		Status:    enums.PublishStatusDraft,
		Slug:      slug,
		Title:     strings.TrimSpace(req.Title),
		Skill:     req.Skill,
		SubType:   req.SubType,
		Content:   datatypes.JSON(req.Content),
	}
	if err := s.tests.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "create exam test failed", appErr, "slug", slug)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam test created", "testID", m.ID, "slug", slug, "category", category.ID)

	draft := &Draft{Test: m}
	if err := validateContent(category.Type, m.Content); err != nil {
		draft.ValidationError = err.Error()
	}
	return draft, nil
}

// ImportTOEICLocal creates (or reuses) a category by slug and inserts a new
// test whose content has already been validated and had its media
// references rewritten to real MinIO keys by the controller — this method
// only owns the DB write, mirroring Create's category/test split. sourceKey
// is the import's own test identity (e.g. "study4_6852"), never the
// "admin:<uuid>" namespace reserved for hand-authored tests.
func (s *AuthoringService) ImportTOEICLocal(ctx context.Context, categorySlug, categoryTitle, testSlug, sourceKey, title string, content []byte) (*Draft, error) {
	if !slugPattern.MatchString(categorySlug) || !slugPattern.MatchString(testSlug) {
		return nil, common.BadRequest("categorySlug and testSlug must be lowercase words separated by single hyphens")
	}
	category, err := s.categories.GetBySlug(ctx, categorySlug)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			appErr := common.FromDBError(err, "exam category")
			logger.Report(ctx, "load category for import failed", appErr, "slug", categorySlug)
			return nil, appErr
		}
		category = &models.ExamCategory{Slug: categorySlug, Title: strings.TrimSpace(categoryTitle), Type: enums.ExamTypeTOEIC}
		if err := s.categories.Create(ctx, category); err != nil {
			appErr := common.FromDBError(err, "exam category")
			logger.Report(ctx, "create category for import failed", appErr, "slug", categorySlug)
			return nil, appErr
		}
	} else if category.Type != enums.ExamTypeTOEIC {
		return nil, common.BadRequest("existing category is not a TOEIC category")
	}

	m := &models.ExamTest{
		CategoryID: category.ID,
		SourceKey:  sourceKey,
		Origin:     enums.ExamOriginImport,
		Status:     enums.PublishStatusDraft,
		Slug:       testSlug,
		Title:      strings.TrimSpace(title),
		Content:    datatypes.JSON(content),
	}
	if err := s.tests.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "import exam test failed", appErr, "slug", testSlug)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam test imported", "testID", m.ID, "slug", testSlug, "category", category.ID)

	draft := &Draft{Test: m}
	if err := validateContent(enums.ExamTypeTOEIC, m.Content); err != nil {
		draft.ValidationError = err.Error()
	}
	return draft, nil
}

func (s *AuthoringService) Update(ctx context.Context, testID string, req requests.UpdateExamTest) (*Draft, error) {
	existing, err := s.loadEditable(ctx, testID)
	if err != nil {
		return nil, err
	}
	slug := strings.TrimSpace(req.Slug)
	if !slugPattern.MatchString(slug) {
		return nil, common.BadRequest("slug must be lowercase words separated by single hyphens")
	}

	m := &models.ExamTest{
		ID:      existing.ID,
		Slug:    slug,
		Title:   strings.TrimSpace(req.Title),
		Skill:   req.Skill,
		SubType: req.SubType,
		Content: datatypes.JSON(req.Content),
	}
	if err := s.tests.Update(ctx, m); err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "update exam test failed", appErr, "testID", testID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam test updated", "testID", testID)

	// Re-read so the caller sees the row as stored, including the columns
	// Update deliberately leaves alone.
	return s.Get(ctx, testID)
}

// Publish is the hard gate: a test only becomes learner-visible once its
// content parses, which is what lets every reader assume a published row
// is well-formed.
func (s *AuthoringService) Publish(ctx context.Context, testID string) (*Draft, error) {
	test, err := s.tests.GetByID(ctx, testID, false)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "load exam test for publish failed", appErr, "testID", testID)
		return nil, appErr
	}
	if test.Category == nil {
		return nil, common.UnprocessableEntity("missing test category")
	}
	if err := validateContent(test.Category.Type, test.Content); err != nil {
		return nil, common.UnprocessableEntity("cannot publish: " + err.Error())
	}
	if err := s.tests.UpdateStatus(ctx, testID, enums.PublishStatusPublished); err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "publish exam test failed", appErr, "testID", testID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam test published", "testID", testID)
	return s.Get(ctx, testID)
}

func (s *AuthoringService) Unpublish(ctx context.Context, testID string) (*Draft, error) {
	if _, err := s.loadEditable(ctx, testID); err != nil {
		return nil, err
	}
	if err := s.tests.UpdateStatus(ctx, testID, enums.PublishStatusDraft); err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "unpublish exam test failed", appErr, "testID", testID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam test unpublished", "testID", testID)
	return s.Get(ctx, testID)
}

// Delete archives the test (soft delete, B7) instead of destroying it, so
// its comments survive instead of cascading away. loadEditable's
// open-attempt check still applies; a test with ANY attempt (not just an
// open one) stays blocked exactly like before — this second check replaces
// the DB's ON DELETE RESTRICT on attempts.exam_test_id, which a
// soft-delete UPDATE never trips.
func (s *AuthoringService) Delete(ctx context.Context, testID string) error {
	if _, err := s.loadEditable(ctx, testID); err != nil {
		return err
	}
	attempts, err := s.attempts.CountByExamTest(ctx, testID)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "failed to check exam attempts before delete", appErr, "testID", testID)
		return appErr
	}
	if attempts > 0 {
		return common.Conflict("exam test is in use and cannot be deleted")
	}
	if err := s.tests.Delete(ctx, testID); err != nil {
		appErr := common.FromDeleteDBError(err, "exam test")
		logger.Report(ctx, "delete exam test failed", appErr, "testID", testID)
		return appErr
	}
	slog.InfoContext(ctx, "exam test deleted", "testID", testID)
	return nil
}

// loadEditable refuses writes to a test that learners are currently
// sitting. Renumbering or removing questions under an in-progress attempt
// would orphan the answers already saved against them; unpublishing first
// stops new attempts and lets the open ones drain.
func (s *AuthoringService) loadEditable(ctx context.Context, testID string) (*models.ExamTest, error) {
	test, err := s.tests.GetByID(ctx, testID, false)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "load exam test for edit failed", appErr, "testID", testID)
		return nil, appErr
	}
	open, err := s.tests.CountOpenAttempts(ctx, testID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "count open attempts failed", appErr, "testID", testID)
		return nil, appErr
	}
	if open > 0 {
		return nil, common.Conflict("this test has attempts in progress; unpublish and wait for them to finish first")
	}
	return &test.ExamTest, nil
}
