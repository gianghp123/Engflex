package tests

import (
	"context"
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
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/controllers"
	"engflex-api/internal/modules/vocabulary/services"
)

type fakeWordAudio struct {
	key string
	err error
}

func (f fakeWordAudio) Ensure(_ context.Context, _ *models.VocabularyItem) (string, error) {
	return f.key, f.err
}

func TestVocabularyItemController_Audio(t *testing.T) {
	gin.SetMode(gin.TestMode)
	itemRepo := repomocks.NewMockVocabularyItemRepository(t)
	userRepo := repomocks.NewMockUserVocabularyRepository(t)
	const itemID = "33333333-3333-3333-3333-333333333333"
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{
		ID: itemID, Term: "burn", Status: enums.PublishStatusPublished,
	}, nil).Once()

	svc := services.NewVocabularyItemService(itemRepo, userRepo)
	ctl := controllers.NewVocabularyItemController(svc, fakeWordAudio{key: "vocab/tts-" + itemID + ".wav"})
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "user_1")
		c.Next()
	})
	r.GET("/vocabulary-items/:id/audio", ctl.Audio)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/vocabulary-items/"+itemID+"/audio", nil)
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		Data struct {
			AudioUS string `json:"audioUs"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "vocab/tts-"+itemID+".wav", body.Data.AudioUS)
}
