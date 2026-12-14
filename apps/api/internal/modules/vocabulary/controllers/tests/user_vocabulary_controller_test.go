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

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/controllers"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
)

const userVocabularyUserID = "user_vocab_1"

// newUserVocabularyRouter mounts the controller behind a stub auth
// middleware. "userID" must match middleware.userIDKey (unexported), the gin
// context key RequireAuth stamps.
func newUserVocabularyRouter(t *testing.T, repo *repomocks.MockUserVocabularyRepository) *gin.Engine {
	items := repomocks.NewMockVocabularyItemRepository(t)
	stateSvc := services.NewUserVocabularyService(repo, items)
	hubSvc := services.NewVocabularyItemService(items, repo)
	ctl := controllers.NewUserVocabularyController(stateSvc, hubSvc)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", userVocabularyUserID)
		c.Next()
	})
	r.GET("/user-vocabulary", ctl.List)
	return r
}

// TestUserVocabularyController_List pins the wire contract the web client
// relies on: GET /user-vocabulary is consumed with apiPage, which throws
// unless the envelope carries `pagination`. Returning common.OK here made
// the whole "My vocabulary" hub render empty even with saved rows.
func TestUserVocabularyController_List(t *testing.T) {
	tests := []struct {
		name       string
		rows       []*models.UserVocabulary
		count      int64
		listErr    error
		countErr   error
		wantStatus int
		wantRows   int
		wantTotal  int64
		wantTerm   string
	}{
		{
			name: "saved rows carry their joined dictionary item",
			rows: []*models.UserVocabulary{{
				UserID:     userVocabularyUserID,
				ItemID:     "11111111-1111-4111-8111-111111111111",
				SourceType: enums.VocabularySourceLesson,
				Item: &models.VocabularyItem{
					ID:         "11111111-1111-4111-8111-111111111111",
					Term:       "give up",
					Definition: "to stop trying",
					CEFR:       cefrPtr(enums.CEFRB2),
					Status:     enums.PublishStatusPublished,
				},
			}},
			count:      1,
			wantStatus: http.StatusOK,
			wantRows:   1,
			wantTotal:  1,
			wantTerm:   "give up",
		},
		{
			name:       "an empty list still carries pagination metadata",
			rows:       []*models.UserVocabulary{},
			count:      0,
			wantStatus: http.StatusOK,
			wantRows:   0,
			wantTotal:  0,
		},
		{
			name:       "list failure is a hidden 500",
			listErr:    assert.AnError,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "count failure is a hidden 500",
			rows:       []*models.UserVocabulary{},
			countErr:   assert.AnError,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			repo := repomocks.NewMockUserVocabularyRepository(t)

			repo.On("ListByUser", mock.Anything, userVocabularyUserID, 20, 20).
				Return(tt.rows, tt.listErr).Once()
			if tt.listErr == nil {
				repo.On("CountByUser", mock.Anything, userVocabularyUserID).
					Return(tt.count, tt.countErr).Once()
			}

			r := newUserVocabularyRouter(t, repo)
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/user-vocabulary?page=2&pageSize=20", nil)
			r.ServeHTTP(w, req)

			require.Equal(t, tt.wantStatus, w.Code)
			if tt.wantStatus != http.StatusOK {
				return
			}

			var body struct {
				Data       []responses.UserVocabularyState `json:"data"`
				Pagination *common.Pagination              `json:"pagination"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.Len(t, body.Data, tt.wantRows)
			require.NotNil(t, body.Pagination, "the web client's apiPage throws without pagination")
			assert.Equal(t, tt.wantTotal, body.Pagination.Total)
			assert.Equal(t, 2, body.Pagination.Page)
			assert.Equal(t, 20, body.Pagination.PageSize)

			if tt.wantTerm != "" {
				require.NotNil(t, body.Data[0].Item, "copier must map the nested item")
				assert.Equal(t, tt.wantTerm, body.Data[0].Item.Term)
			}
		})
	}
}

func cefrPtr(v enums.CEFR) *enums.CEFR { return &v }
