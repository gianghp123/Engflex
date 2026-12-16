package tests

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/exams/controllers"
	"engflex-api/internal/modules/exams/services"
	"engflex-api/internal/server/middleware"
)

func newExamController(
	t *testing.T,
	categories *repomocks.MockExamCategoryRepository,
	tests *repomocks.MockExamTestRepository,
) *controllers.ExamController {
	t.Helper()
	return controllers.NewExamController(
		services.NewCatalogService(categories, tests, nil),
		services.NewAttemptService(
			repomocks.NewMockAttemptRepository(t),
			tests,
			repomocks.NewMockTransactionManager(t),
		),
		accessservices.DefaultCreditCostReader{},
	)
}

// An admin opening the learner catalogue must still see only published tests:
// drafts live behind the /admin listing routes, never in the learner hub.
func TestPublicCatalogNeverExposesDraftsToAdmins(t *testing.T) {
	gin.SetMode(gin.TestMode)
	raw, err := os.ReadFile("../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)
	categoryID := uuid.NewString()
	testID := uuid.NewString()
	slug := "ets-preview-test"

	validCatalog := func() *models.ExamTestCatalog {
		return &models.ExamTestCatalog{ExamTest: models.ExamTest{
			ID:         testID,
			CategoryID: categoryID,
			Slug:       slug,
			Title:      "Synthetic",
			Content:    datatypes.JSON(raw),
			Category:   &models.ExamCategory{ID: categoryID, Type: enums.ExamTypeTOEIC},
		}}
	}

	t.Run("list categories forces published scope", func(t *testing.T) {
		categories := repomocks.NewMockExamCategoryRepository(t)
		tests := repomocks.NewMockExamTestRepository(t)
		categories.On("List", mock.Anything, repositories.ExamCategoryFilter{
			Type:          enums.ExamTypeTOEIC,
			OnlyPublished: true,
		}).Return([]*models.ExamCategoryCatalog{}, nil).Once()

		ctl := newExamController(t, categories, tests)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("userID", "admin-user")
			c.Set("role", enums.UserRoleAdmin)
		})
		r.GET("/exam-categories", ctl.ListCategories)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/exam-categories?type=toeic", nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("list tests forces published scope and ignores publishStatus", func(t *testing.T) {
		categories := repomocks.NewMockExamCategoryRepository(t)
		tests := repomocks.NewMockExamTestRepository(t)
		categories.On("GetByID", mock.Anything, categoryID).
			Return(&models.ExamCategory{ID: categoryID, Type: enums.ExamTypeTOEIC}, nil).Once()
		want := mock.MatchedBy(func(f repositories.ExamTestFilter) bool {
			return f.OnlyPublished && f.Status == "" && f.Search == ""
		})
		tests.On("ListByCategory", mock.Anything, categoryID, want).
			Return([]*models.ExamTestCatalog{}, nil).Once()
		tests.On("CountByCategory", mock.Anything, categoryID, want).
			Return(int64(0), nil).Once()

		ctl := newExamController(t, categories, tests)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("userID", "admin-user")
			c.Set("role", enums.UserRoleAdmin)
		})
		r.GET("/exam-categories/:categoryId/tests", ctl.ListTests)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
			"/exam-categories/"+categoryID+"/tests?publishStatus=draft", nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("get test by id forces published scope", func(t *testing.T) {
		categories := repomocks.NewMockExamCategoryRepository(t)
		tests := repomocks.NewMockExamTestRepository(t)
		tests.On("GetByID", mock.Anything, testID, true).
			Return(validCatalog(), nil).Once()

		ctl := newExamController(t, categories, tests)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("userID", "admin-user")
			c.Set("role", enums.UserRoleAdmin)
		})
		r.GET("/exam-tests/:id", ctl.GetTest)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/exam-tests/"+testID, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("get test by slug forces published scope", func(t *testing.T) {
		categories := repomocks.NewMockExamCategoryRepository(t)
		tests := repomocks.NewMockExamTestRepository(t)
		tests.On("GetBySlug", mock.Anything, slug, true).
			Return(validCatalog(), nil).Once()

		ctl := newExamController(t, categories, tests)
		r := gin.New()
		r.Use(func(c *gin.Context) {
			c.Set("userID", "admin-user")
			c.Set("role", enums.UserRoleAdmin)
		})
		r.GET("/exam-tests/by-slug/:slug", ctl.GetTestBySlug)

		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/exam-tests/by-slug/"+slug, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})
}

func TestAdminCatalogListing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	categoryID := uuid.NewString()

	for _, tc := range []struct {
		name   string
		role   enums.UserRole
		status int
	}{
		{name: "admin allowed", role: enums.UserRoleAdmin, status: http.StatusOK},
		{name: "non-admin forbidden", role: enums.UserRoleUser, status: http.StatusForbidden},
	} {
		t.Run("categories/"+tc.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			tests := repomocks.NewMockExamTestRepository(t)
			if tc.status == http.StatusOK {
				categories.On("List", mock.Anything, repositories.ExamCategoryFilter{
					Type:          enums.ExamTypeTOEIC,
					OnlyPublished: false,
				}).Return([]*models.ExamCategoryCatalog{}, nil).Once()
			}
			ctl := newExamController(t, categories, tests)
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set("userID", "viewer")
				c.Set("role", tc.role)
			})
			r.GET("/admin/exam-categories", middleware.RequireAdmin(), ctl.AdminListCategories)

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/exam-categories?type=toeic", nil))
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
		})

		t.Run("tests/"+tc.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			tests := repomocks.NewMockExamTestRepository(t)
			if tc.status == http.StatusOK {
				categories.On("GetByID", mock.Anything, categoryID).
					Return(&models.ExamCategory{ID: categoryID, Type: enums.ExamTypeTOEIC}, nil).Once()
				want := mock.MatchedBy(func(f repositories.ExamTestFilter) bool {
					return !f.OnlyPublished && f.Status == enums.PublishStatusDraft
				})
				tests.On("ListByCategory", mock.Anything, categoryID, want).
					Return([]*models.ExamTestCatalog{}, nil).Once()
				tests.On("CountByCategory", mock.Anything, categoryID, want).
					Return(int64(0), nil).Once()
			}
			ctl := newExamController(t, categories, tests)
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set("userID", "viewer")
				c.Set("role", tc.role)
			})
			r.GET("/admin/exam-categories/:categoryId/tests", middleware.RequireAdmin(), ctl.AdminListTests)

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
				"/admin/exam-categories/"+categoryID+"/tests?publishStatus=draft", nil))
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
		})
	}
}
