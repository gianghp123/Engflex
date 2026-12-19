package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

func (f fakeWordAudio) EnsureWord(_ context.Context, _ string) (string, error) {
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

func TestVocabularyItemController_WordAudio(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const wantKey = "vocab/tts-word-abc.wav"
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantKey    string
	}{
		{
			name:       "valid word returns key",
			body:       `{"term":"Good"}`,
			wantStatus: http.StatusOK,
			wantKey:    wantKey,
		},
		{
			name:       "missing term is rejected",
			body:       `{"term":""}`,
			wantStatus: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			itemRepo := repomocks.NewMockVocabularyItemRepository(t)
			userRepo := repomocks.NewMockUserVocabularyRepository(t)
			svc := services.NewVocabularyItemService(itemRepo, userRepo)
			ctl := controllers.NewVocabularyItemController(svc, fakeWordAudio{key: wantKey})
			r := gin.New()
			r.POST("/vocabulary-items/word-audio", ctl.WordAudio)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/vocabulary-items/word-audio", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(rec, req)

			require.Equal(t, tt.wantStatus, rec.Code)
			if tt.wantKey == "" {
				return
			}
			var body struct {
				Data struct {
					AudioUS string `json:"audioUs"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tt.wantKey, body.Data.AudioUS)
		})
	}
}
