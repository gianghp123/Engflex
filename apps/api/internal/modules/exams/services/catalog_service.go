package services

import (
	"context"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/exams/ielts"
	"engflex-api/internal/exams/toeic"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/utils"
)

type CatalogService struct {
	categories repositories.ExamCategoryRepository
	tests      repositories.ExamTestRepository
	comments   repositories.CommentRepository
}

func NewCatalogService(
	categories repositories.ExamCategoryRepository,
	tests repositories.ExamTestRepository,
	comments repositories.CommentRepository,
) *CatalogService {
	return &CatalogService{categories: categories, tests: tests, comments: comments}
}

// usage computes the admin delete-impact block for one exam test.
func (s *CatalogService) usage(ctx context.Context, id string) []common.UsageItem {
	comments, _ := s.comments.CountByTarget(ctx, repositories.CommentTarget{ExamTestID: &id})
	return []common.UsageItem{
		{Label: "comments", Count: comments},
	}
}

// GetTest is the learner-facing read: onlyPublished is kept explicit so
// callers must decide, but public handlers always pass true.
func (s *CatalogService) GetTest(ctx context.Context, testID string, onlyPublished bool) (*models.ExamTestCatalog, error) {
	test, err := s.tests.GetByID(ctx, testID, onlyPublished)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "get exam test failed", appErr, "testID", testID)
		return nil, appErr
	}
	if !onlyPublished {
		test.Usage = s.usage(ctx, test.ID)
	}
	return s.parseCatalogTest(ctx, test, "testID", testID)
}

// GetTestBySlug is the additive slug-keyed read beside GetTest. The web
// route passes the slug; the exam DTO already exposes it, so no contract
// changes.
func (s *CatalogService) GetTestBySlug(ctx context.Context, slug string, onlyPublished bool) (*models.ExamTestCatalog, error) {
	test, err := s.tests.GetBySlug(ctx, slug, onlyPublished)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "get exam test by slug failed", appErr, "slug", slug)
		return nil, appErr
	}
	if !onlyPublished {
		test.Usage = s.usage(ctx, test.ID)
	}
	return s.parseCatalogTest(ctx, test, "slug", slug)
}

// parseCatalogTest validates the category, parses the type-specific content,
// and stamps the duration. The caller supplies the log key so id- and
// slug-keyed reads stay greppable in logs.
func (s *CatalogService) parseCatalogTest(ctx context.Context, test *models.ExamTestCatalog, key, value string) (*models.ExamTestCatalog, error) {
	if test.Category == nil {
		return nil, common.UnprocessableEntity("missing test category")
	}

	var err error
	switch test.Category.Type {
	case enums.ExamTypeTOEIC:
		test.ParsedContent, err = toeic.ParseContent(test.Content)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "parse catalog exam failed", appErr, key, value, "error", err)
			return nil, appErr
		}
		test.DurationMinutes = toeic.DurationMinutes
	case enums.ExamTypeIELTS:
		test.ParsedIeltsContent, err = ielts.ParseContent(test.Content)
		if err != nil {
			appErr := common.Internal()
			logger.Report(ctx, "parse catalog ielts exam failed", appErr, key, value, "error", err)
			return nil, appErr
		}
		skill := enums.ExamSkillReading
		if test.Skill != nil {
			skill = *test.Skill
		}
		switch skill {
		case enums.ExamSkillListening:
			test.DurationMinutes = ielts.ListeningDurationMinutes
		case enums.ExamSkillWriting:
			test.DurationMinutes = ielts.WritingDurationMinutes
		default:
			test.DurationMinutes = ielts.ReadingDurationMinutes
		}
	default:
		return nil, common.UnprocessableEntity("unsupported exam type")
	}

	slog.InfoContext(ctx, "exam test retrieved", key, value)
	return test, nil
}

func (s *CatalogService) ListCategories(ctx context.Context, f repositories.ExamCategoryFilter) ([]*models.ExamCategoryCatalog, error) {
	if f.Type != "" && f.Type != enums.ExamTypeTOEIC && f.Type != enums.ExamTypeIELTS {
		return nil, common.BadRequest("invalid exam type")
	}
	categories, err := s.categories.List(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "list exam categories failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam categories listed", "count", len(categories))
	return categories, nil
}

func (s *CatalogService) ListTests(ctx context.Context, categoryID string, req requests.ListExamTests, includeDrafts bool) ([]*models.ExamTestCatalog, int64, error) {
	category, err := s.categories.GetByID(ctx, categoryID)
	if err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "find exam category failed", appErr, "categoryID", categoryID)
		return nil, 0, appErr
	}
	if category.Type != enums.ExamTypeTOEIC && category.Type != enums.ExamTypeIELTS {
		return nil, 0, common.UnprocessableEntity("unsupported exam type")
	}
	page, pageSize := req.Page, req.PageSize
	if page < 1 {
		page = common.DefaultPage
	}
	if pageSize < 1 {
		pageSize = common.DefaultPageSize
	}
	if pageSize > common.MaxPageSize {
		pageSize = common.MaxPageSize
	}
	status := req.PublishStatus
	if !includeDrafts {
		status = ""
	}
	f := repositories.ExamTestFilter{
		Search:        strings.TrimSpace(req.Search),
		Status:        status,
		Skill:         req.Skill,
		SubType:       req.SubType,
		OnlyPublished: !includeDrafts,
		Limit:         pageSize,
		Offset:        utils.Offset(page, pageSize),
	}
	tests, err := s.tests.ListByCategory(ctx, categoryID, f)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "list exam tests failed", appErr, "categoryID", categoryID)
		return nil, 0, appErr
	}
	// A row whose content will not parse is dropped from the page rather
	// than failing it. This loop used to return Internal on the first bad
	// test, which meant one unreadable row took down the whole category
	// listing for every learner — and listing it with nil content is no
	// better, since opening it would only fail again in GetTest. The cost
	// is that `total` below counts a test the page does not show; that is
	// a cosmetic artefact of a state that should not occur, and far
	// cheaper than a 500.
	listable := tests[:0]
	for _, test := range tests {
		switch category.Type {
		case enums.ExamTypeTOEIC:
			test.DurationMinutes = toeic.DurationMinutes
			test.ParsedContent, err = toeic.ParseContent(test.Content)
			if err != nil {
				logger.Report(ctx, "skipping unparseable exam in catalog", err, "testID", test.ID, "type", category.Type)
				continue
			}
		case enums.ExamTypeIELTS:
			skill := enums.ExamSkillReading
			if test.Skill != nil {
				skill = *test.Skill
			}
			switch skill {
			case enums.ExamSkillListening:
				test.DurationMinutes = ielts.ListeningDurationMinutes
			case enums.ExamSkillWriting:
				test.DurationMinutes = ielts.WritingDurationMinutes
			default:
				test.DurationMinutes = ielts.ReadingDurationMinutes
			}
			test.ParsedIeltsContent, err = ielts.ParseContent(test.Content)
			if err != nil {
				logger.Report(ctx, "skipping unparseable exam in catalog", err, "testID", test.ID, "type", category.Type)
				continue
			}
		}
		listable = append(listable, test)
	}
	tests = listable
	total, err := s.tests.CountByCategory(ctx, categoryID, f)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "count exam tests failed", appErr, "categoryID", categoryID)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "exam tests listed", "categoryID", categoryID, "count", len(tests), "total", total)
	return tests, total, nil
}
