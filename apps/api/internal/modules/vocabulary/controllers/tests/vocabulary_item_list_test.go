package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/controllers"
	"engflex-api/internal/modules/vocabulary/services"
)

func newVocabularyItemRouter(t *testing.T, repo *repomocks.MockVocabularyItemRepository) *gin.Engine {
	t.Helper()
	userRepo := repomocks.NewMockUserVocabularyRepository(t)
	svc := services.NewVocabularyItemService(repo, userRepo)
	ctl := controllers.NewVocabularyItemController(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "admin_1")
		c.Set("role", enums.UserRoleAdmin)
		c.Next()
	})
	r.GET("/vocabulary-items", ctl.List)
	return r
}

func TestVocabularyItemController_ListBindsFilters(t *testing.T) {
	repo := repomocks.NewMockVocabularyItemRepository(t)
	want := repositories.VocabularyItemFilter{
		Search: "web", CEFR: enums.CEFRB1, Status: enums.PublishStatusDraft,
		OnlyPublished: false, Limit: 5, Offset: 5,
	}
	repo.On("List", mock.Anything, want).Return([]*models.VocabularyItem{}, nil).Once()
	repo.On("Count", mock.Anything, want).Return(int64(0), nil).Once()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/vocabulary-items?search=%20web%20&cefr=B1&publishStatus=draft&page=2&pageSize=5", nil)
	newVocabularyItemRouter(t, repo).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, int64(0), body.Pagination.Total)
}

func TestVocabularyItemController_ListRejectsUnknownStatus(t *testing.T) {
	repo := repomocks.NewMockVocabularyItemRepository(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/vocabulary-items?publishStatus=archived", nil)
	newVocabularyItemRouter(t, repo).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
