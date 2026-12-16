package tests

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/modules/exams/controllers"
	"engflex-api/internal/modules/exams/services"
	"engflex-api/internal/storage"
)

func TestAuthoringController_UploadMedia_Validation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeReq := func(fields map[string]string, fileName string, body []byte) *http.Request {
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
		req := httptest.NewRequest(http.MethodPost, "/exam-tests/upload", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		return req
	}

	tests := []struct {
		name        string
		withStorage bool
		fields      map[string]string
		fileName    string
		body        []byte
		wantStatus  int
	}{
		{
			name:        "returns 503 when storage client is nil",
			withStorage: false,
			fields:      map[string]string{"examType": "ielts", "categorySlug": "ielts-academic", "testSlug": "test-1"},
			fileName:    "audio.mp3",
			body:        []byte("fake"),
			wantStatus:  http.StatusServiceUnavailable,
		},
		{
			name:        "rejects invalid examType",
			withStorage: true,
			fields:      map[string]string{"examType": "other", "categorySlug": "cat-1", "testSlug": "test-1"},
			fileName:    "audio.mp3",
			body:        []byte("fake"),
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "rejects invalid slug",
			withStorage: true,
			fields:      map[string]string{"examType": "ielts", "categorySlug": "Bad_Slug", "testSlug": "test-1"},
			fileName:    "audio.mp3",
			body:        []byte("fake"),
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "rejects unsupported extension",
			withStorage: true,
			fields:      map[string]string{"examType": "toeic", "categorySlug": "ets-2024", "testSlug": "test-1"},
			fileName:    "content.json",
			body:        []byte("{}"),
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "rejects mismatched kind and extension",
			withStorage: true,
			fields:      map[string]string{"examType": "ielts", "categorySlug": "ielts-academic", "testSlug": "test-1", "kind": "audio"},
			fileName:    "diagram.png",
			body:        []byte("png"),
			wantStatus:  http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sc *storage.Client
			if tt.withStorage {
				sc = &storage.Client{}
			}
			ctl := controllers.NewAuthoringController(services.NewAuthoringService(nil, nil, nil), sc)
			r := gin.New()
			r.POST("/exam-tests/upload", ctl.UploadMedia)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, makeReq(tt.fields, tt.fileName, tt.body))
			assert.Equal(t, tt.wantStatus, rec.Code)
		})
	}
}
