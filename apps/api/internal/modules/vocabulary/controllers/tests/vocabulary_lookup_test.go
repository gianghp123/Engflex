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
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/controllers"
	"engflex-api/internal/modules/vocabulary/services"
)

func TestVocabularyItemController_LookupReportsMatchedForm(t *testing.T) {
	gin.SetMode(gin.TestMode)
	itemRepo := repomocks.NewMockVocabularyItemRepository(t)
	userRepo := repomocks.NewMockUserVocabularyRepository(t)

	verb := enums.VocabularyPartOfSpeechVerb
	run := &models.VocabularyItem{
		ID:           "33333333-3333-3333-3333-333333333333",
		Term:         "run",
		PartOfSpeech: &verb,
	}
	itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", "running").
		Return(nil, gorm.ErrRecordNotFound).Once()
	itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", "run").
		Return(run, nil).Once()
	userRepo.On("Get", mock.Anything, "user_1", run.ID).
		Return(nil, gorm.ErrRecordNotFound).Once()

	svc := services.NewVocabularyItemService(itemRepo, userRepo)
	ctl := controllers.NewVocabularyItemController(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "user_1")
		c.Next()
	})
	r.GET("/vocabulary-items/lookup", ctl.Lookup)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/vocabulary-items/lookup?term=running", nil)
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Data struct {
			Item struct {
				Term string `json:"term"`
			} `json:"item"`
			MatchedForm string `json:"matchedForm"`
			FormType    string `json:"formType"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "run", body.Data.Item.Term)
	assert.Equal(t, "running", body.Data.MatchedForm)
	assert.Equal(t, "present participle", body.Data.FormType)
}

func TestVocabularyItemController_LookupPrefersStoredFormType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	itemRepo := repomocks.NewMockVocabularyItemRepository(t)
	userRepo := repomocks.NewMockUserVocabularyRepository(t)

	verb := enums.VocabularyPartOfSpeechVerb
	run := &models.VocabularyItem{
		ID:           "33333333-3333-3333-3333-333333333333",
		Term:         "run",
		PartOfSpeech: &verb,
		Details: models.VocabularyDetails{
			WordForms: []models.WordForm{{FormType: "custom past", Forms: []string{"ran"}}},
		},
	}
	itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", "ran").
		Return(nil, gorm.ErrRecordNotFound).Once()
	itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", "run").
		Return(run, nil).Once()
	userRepo.On("Get", mock.Anything, "user_1", run.ID).
		Return(nil, gorm.ErrRecordNotFound).Once()

	svc := services.NewVocabularyItemService(itemRepo, userRepo)
	ctl := controllers.NewVocabularyItemController(svc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "user_1")
		c.Next()
	})
	r.GET("/vocabulary-items/lookup", ctl.Lookup)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/vocabulary-items/lookup?term=ran", nil)
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Data struct {
			MatchedForm string `json:"matchedForm"`
			FormType    string `json:"formType"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "ran", body.Data.MatchedForm)
	assert.Equal(t, "custom past", body.Data.FormType)
}
