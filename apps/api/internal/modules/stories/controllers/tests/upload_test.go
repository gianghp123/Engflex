package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/stories/controllers"
	"engflex-api/internal/modules/stories/services"
)

type presignCall struct {
	bucket string
	key    string
}

type fakeStoryAssetStorage struct {
	calls []presignCall
	err   error
}

func (f *fakeStoryAssetStorage) PresignedPutURL(_ context.Context, bucket, key string, _ time.Duration) (string, error) {
	f.calls = append(f.calls, presignCall{bucket: bucket, key: key})
	if f.err != nil {
		return "", f.err
	}
	return "https://minio.example/" + bucket + "/" + key + "?signed", nil
}

func newUploadRouter(t *testing.T, store controllers.StoryAssetStorage) *gin.Engine {
	t.Helper()
	repo := repomocks.NewMockStoryRepository(t)
	svc := services.NewStoryService(
		repo,
		nil,
		repomocks.NewMockBookmarkRepository(t),
		repomocks.NewMockCommentRepository(t),
	)
	ctl := controllers.NewStoryController(svc, store)
	r := gin.New()
	r.POST("/stories/upload", ctl.Upload)
	return r
}

func storyUploadRequest(t *testing.T, slug, filename string) *http.Request {
	t.Helper()
	body, err := json.Marshal(map[string]string{"slug": slug, "filename": filename})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/stories/upload", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestStoryController_Upload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		withStore     bool
		storeErr      error
		slug          string
		filename      string
		wantStatus    int
		wantCalls     int
		wantKeySuffix string
	}{
		{
			name:          "presigns audio under slug assets",
			withStore:     true,
			slug:          "too-big-too-small",
			filename:      "narration.mp3",
			wantStatus:    http.StatusOK,
			wantCalls:     1,
			wantKeySuffix: ".mp3",
		},
		{
			name:          "presigns image and normalizes extension case",
			withStore:     true,
			slug:          "cinderella",
			filename:      "Cover.PNG",
			wantStatus:    http.StatusOK,
			wantCalls:     1,
			wantKeySuffix: ".png",
		},
		{
			name:       "rejects missing slug",
			withStore:  true,
			filename:   "narration.mp3",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects invalid slug",
			withStore:  true,
			slug:       "Bad Slug",
			filename:   "narration.mp3",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects path traversal slug",
			withStore:  true,
			slug:       "../evil",
			filename:   "narration.mp3",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects missing filename",
			withStore:  true,
			slug:       "cinderella",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "returns 503 when storage is not configured",
			withStore:  false,
			slug:       "cinderella",
			filename:   "narration.mp3",
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "returns 500 when presign fails",
			withStore:  true,
			storeErr:   errors.New("minio unavailable"),
			slug:       "cinderella",
			filename:   "narration.mp3",
			wantStatus: http.StatusInternalServerError,
			wantCalls:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var store controllers.StoryAssetStorage
			fake := &fakeStoryAssetStorage{err: tt.storeErr}
			if tt.withStore {
				store = fake
			}
			r := newUploadRouter(t, store)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, storyUploadRequest(t, tt.slug, tt.filename))

			assert.Equal(t, tt.wantStatus, rec.Code)
			require.Len(t, fake.calls, tt.wantCalls)
			if tt.wantStatus != http.StatusOK {
				return
			}
			call := fake.calls[0]
			assert.Equal(t, "stories", call.bucket)

			parts := strings.Split(call.key, "/")
			require.Len(t, parts, 3)
			assert.Equal(t, tt.slug, parts[0])
			assert.Equal(t, "assets", parts[1])
			assert.True(t, strings.HasSuffix(parts[2], tt.wantKeySuffix))

			var envelope struct {
				Data struct {
					UploadURL string `json:"uploadUrl"`
					URL       string `json:"url"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
			assert.Equal(t, "/api/media/stories/"+call.key, envelope.Data.URL)
			assert.Contains(t, envelope.Data.UploadURL, call.key)
		})
	}
}
