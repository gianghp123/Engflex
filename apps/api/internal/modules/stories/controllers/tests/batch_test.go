package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/stories/controllers"
	"engflex-api/internal/modules/stories/services"
)

func newBatchRouter(t *testing.T) (*gin.Engine, *repomocks.MockStoryRepository) {
	t.Helper()
	// No expectations: any service call fails the test, pinning that invalid
	// bodies never reach the repository.
	repo := repomocks.NewMockStoryRepository(t)
	svc := services.NewStoryService(repo, nil, repomocks.NewMockBookmarkRepository(t), repomocks.NewMockCommentRepository(t))
	ctl := controllers.NewStoryController(svc, nil)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "learner_1")
		c.Set("role", enums.UserRoleUser)
		c.Next()
	})
	r.POST("/stories/batch", ctl.Batch)
	return r, repo
}

func batchBody(t *testing.T, ids []string) *bytes.Reader {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"ids": ids})
	require.NoError(t, err)
	return bytes.NewReader(raw)
}

func TestStoryController_BatchValidation(t *testing.T) {
	manyIDs := make([]string, 101)
	for i := range manyIDs {
		manyIDs[i] = uuid.NewString()
	}

	tests := []struct {
		name string
		body *bytes.Reader
	}{
		{
			name: "empty ids",
			body: batchBody(t, []string{}),
		},
		{
			name: "missing ids key",
			body: bytes.NewReader([]byte(`{}`)),
		},
		{
			name: "more than 100 ids",
			body: batchBody(t, manyIDs),
		},
		{
			name: "non-uuid id",
			body: batchBody(t, []string{"not-a-uuid"}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := newBatchRouter(t)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/stories/batch", tt.body)
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Code)
			var body struct {
				Message string `json:"message"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.NotEmpty(t, body.Message)
			// Strict mocks (NewMockStoryRepository) fail on any unexpected
			// call, so 400 here also proves the service was never reached.
		})
	}
}
