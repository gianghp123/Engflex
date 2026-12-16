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

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/videos/controllers"
	"engflex-api/internal/modules/videos/dtos/responses"
	"engflex-api/internal/modules/videos/services"
)

// recordingAttacher is the PracticeStatusAttacher test double: it records the
// ids it was asked to fill so the test pins the batch contract (one call with
// every page id and the caller userID), then fills a fixed status.
type recordingAttacher struct {
	calls  int
	userID string
	ids    []string
	err    error
}

func (r *recordingAttacher) AttachPracticeStatus(ctx context.Context, userID string, videos []*responses.VideoExerciseResponse) error {
	r.calls++
	r.userID = userID
	for _, v := range videos {
		r.ids = append(r.ids, v.ID)
	}
	if r.err != nil {
		return r.err
	}
	for _, v := range videos {
		v.Practice = &responses.VideoPracticeStatus{Dictation: true, Shadowing: false}
	}
	return nil
}

var (
	videoListCategory = &models.VideoCategory{
		ID: "22222222-2222-2222-2222-222222222222", Slug: "trailer", Name: "Trailer",
	}
	videoListRows = []*models.VideoExercise{
		{
			ID: "11111111-1111-1111-1111-111111111111", Slug: "one", Title: "One",
			Status: enums.PublishStatusPublished, CategoryID: &videoListCategory.ID, Category: videoListCategory,
		},
		{
			ID: "33333333-3333-3333-3333-333333333333", Slug: "two", Title: "Two",
			Status: enums.PublishStatusPublished, CategoryID: &videoListCategory.ID, Category: videoListCategory,
		},
	}
	videoListFilter = repositories.VideoExerciseFilter{OnlyPublished: true, Limit: 10, Offset: 0}
)

func newVideoListRouter(repo *repomocks.MockVideoExerciseRepository, attacher *recordingAttacher) *gin.Engine {
	// List never computes the admin usage block, so the bookmark/comment/
	// deck-item repos are never touched here.
	svc := services.NewVideoExerciseService(repo, nil, nil, nil, nil)
	ctl := controllers.NewVideoExerciseController(svc, attacher)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("userID", "learner_1")
		c.Set("role", enums.UserRoleUser)
		c.Next()
	})
	r.GET("/video-exercises", ctl.List)
	return r
}

type videoListBody struct {
	Data []struct {
		ID       string `json:"id"`
		Category *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"category"`
		Practice *struct {
			Dictation bool `json:"dictation"`
			Shadowing bool `json:"shadowing"`
		} `json:"practice"`
	} `json:"data"`
}

func TestVideoExerciseController_ListAttachesCategoryAndPractice(t *testing.T) {
	repo := repomocks.NewMockVideoExerciseRepository(t)
	repo.On("List", mock.Anything, videoListFilter).Return(videoListRows, nil).Once()
	repo.On("Count", mock.Anything, videoListFilter).Return(int64(2), nil).Once()
	attacher := &recordingAttacher{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/video-exercises", nil)
	newVideoListRouter(repo, attacher).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	// One batched attach call with every page id and the caller userID.
	assert.Equal(t, 1, attacher.calls)
	assert.Equal(t, "learner_1", attacher.userID)
	assert.ElementsMatch(t, []string{
		"11111111-1111-1111-1111-111111111111",
		"33333333-3333-3333-3333-333333333333",
	}, attacher.ids)

	var body videoListBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Data, 2)
	for _, row := range body.Data {
		require.NotNil(t, row.Category, "list card must carry its category")
		assert.Equal(t, videoListCategory.ID, row.Category.ID)
		assert.Equal(t, "Trailer", row.Category.Name)
		require.NotNil(t, row.Practice, "list card must carry practice status")
		assert.True(t, row.Practice.Dictation)
		assert.False(t, row.Practice.Shadowing)
	}
}

func TestVideoExerciseController_ListAttacherError(t *testing.T) {
	repo := repomocks.NewMockVideoExerciseRepository(t)
	repo.On("List", mock.Anything, videoListFilter).Return(videoListRows, nil).Once()
	repo.On("Count", mock.Anything, videoListFilter).Return(int64(2), nil).Once()
	attacher := &recordingAttacher{err: common.ServiceUnavailable("practice unavailable")}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/video-exercises", nil)
	newVideoListRouter(repo, attacher).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	var body struct {
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Contains(t, body.Message, "practice unavailable")
}
