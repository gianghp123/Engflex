package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/stories/controllers"
	"engflex-api/internal/modules/stories/services"
)

type uploadCall struct {
	bucket      string
	key         string
	contentType string
	size        int64
	body        []byte
}

type fakeStoryAssetStorage struct {
	calls []uploadCall
	err   error
}

func (f *fakeStoryAssetStorage) Upload(_ context.Context, bucket, key string, reader io.Reader, size int64, contentType string) error {
	body, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	f.calls = append(f.calls, uploadCall{
		bucket:      bucket,
		key:         key,
		contentType: contentType,
		size:        size,
		body:        body,
	})
	return f.err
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

func storyUploadRequest(t *testing.T, fields map[string]string, fileName string, body []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		require.NoError(t, w.WriteField(k, v))
	}
	if fileName != "" {
		part, err := w.CreateFormFile("file", fileName)
		require.NoError(t, err)
		_, err = part.Write(body)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	req := httptest.NewRequest(http.MethodPost, "/stories/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestStoryController_Upload(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name          string
		withStore     bool
		storeErr      error
		fields        map[string]string
		fileName      string
		body          []byte
		wantStatus    int
		wantCalls     int
		wantSlug      string
		wantKeySuffix string
	}{
		{
			name:          "uploads audio under slug assets",
			withStore:     true,
			fields:        map[string]string{"slug": "too-big-too-small"},
			fileName:      "narration.mp3",
			body:          []byte("mp3-bytes"),
			wantStatus:    http.StatusOK,
			wantCalls:     1,
			wantSlug:      "too-big-too-small",
			wantKeySuffix: ".mp3",
		},
		{
			name:          "uploads image and normalizes extension case",
			withStore:     true,
			fields:        map[string]string{"slug": "cinderella"},
			fileName:      "Cover.PNG",
			body:          []byte("png-bytes"),
			wantStatus:    http.StatusOK,
			wantCalls:     1,
			wantSlug:      "cinderella",
			wantKeySuffix: ".png",
		},
		{
			name:       "rejects missing slug",
			withStore:  true,
			fields:     map[string]string{},
			fileName:   "narration.mp3",
			body:       []byte("mp3"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects invalid slug",
			withStore:  true,
			fields:     map[string]string{"slug": "Bad Slug"},
			fileName:   "narration.mp3",
			body:       []byte("mp3"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects path traversal slug",
			withStore:  true,
			fields:     map[string]string{"slug": "../evil"},
			fileName:   "narration.mp3",
			body:       []byte("mp3"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects missing file",
			withStore:  true,
			fields:     map[string]string{"slug": "cinderella"},
			fileName:   "",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "returns 503 when storage is not configured",
			withStore:  false,
			fields:     map[string]string{"slug": "cinderella"},
			fileName:   "narration.mp3",
			body:       []byte("mp3"),
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "returns 500 when storage upload fails",
			withStore:  true,
			storeErr:   errors.New("minio unavailable"),
			fields:     map[string]string{"slug": "cinderella"},
			fileName:   "narration.mp3",
			body:       []byte("mp3"),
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
			r.ServeHTTP(rec, storyUploadRequest(t, tt.fields, tt.fileName, tt.body))

			assert.Equal(t, tt.wantStatus, rec.Code)
			require.Len(t, fake.calls, tt.wantCalls)
			if tt.wantStatus != http.StatusOK {
				return
			}
			call := fake.calls[0]
			assert.Equal(t, "stories", call.bucket)
			assert.Equal(t, int64(len(tt.body)), call.size)
			assert.Equal(t, tt.body, call.body)

			parts := strings.Split(call.key, "/")
			require.Len(t, parts, 3)
			assert.Equal(t, tt.wantSlug, parts[0])
			assert.Equal(t, "assets", parts[1])
			assert.True(t, strings.HasSuffix(parts[2], tt.wantKeySuffix))

			var envelope struct {
				Data struct {
					URL string `json:"url"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
			assert.Equal(t, "/api/media/stories/"+call.key, envelope.Data.URL)
		})
	}
}
