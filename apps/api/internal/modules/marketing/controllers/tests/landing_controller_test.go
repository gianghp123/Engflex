package tests

import (
	"context"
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
	"engflex-api/internal/modules/marketing/controllers"
	"engflex-api/internal/modules/marketing/services"
)

func landingService(t *testing.T) *services.LandingService {
	t.Helper()
	sections := repomocks.NewMockLessonSectionRepository(t)
	activities := repomocks.NewMockLessonActivityRepository(t)
	topics := repomocks.NewMockScenarioTopicRepository(t)
	scenarios := repomocks.NewMockScenarioRepository(t)

	sections.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).
		Return([]*models.LessonSection{{CEFRBand: enums.CEFRA1, Units: []*models.Lesson{{Slug: "a1", Title: "A1"}}}}, nil).Once()
	activities.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(42), nil).Once()
	topics.EXPECT().ListWithCounts(mock.Anything).
		Return([]*models.ScenarioTopicCatalog{{ScenarioTopic: models.ScenarioTopic{Slug: "food", Name: "Food", ShortName: "Food"}, ScenarioCount: 2}}, nil).Once()
	scenarios.EXPECT().ListPublishedLevels(mock.Anything).
		Return([]enums.ScenarioDifficulty{enums.ScenarioDifficultyA1}, nil).Once()

	return services.NewLandingService(sections, activities, topics, scenarios)
}

func TestLandingEndpointIsPublicAndCacheable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctl := controllers.NewLandingController(landingService(t))
	r := gin.New()
	r.GET("/marketing/landing", ctl.Get)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/marketing/landing", nil))

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "public, max-age=60", w.Header().Get("Cache-Control"))
	assert.Contains(t, w.Body.String(), `"lessons"`)
	assert.Contains(t, w.Body.String(), `"scenarios"`)
}

func TestLandingEndpointServiceFailureIs503(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sections := repomocks.NewMockLessonSectionRepository(t)
	sections.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).
		Return(nil, context.DeadlineExceeded).Once()
	activities := repomocks.NewMockLessonActivityRepository(t)
	topics := repomocks.NewMockScenarioTopicRepository(t)
	scenarios := repomocks.NewMockScenarioRepository(t)
	ctl := controllers.NewLandingController(services.NewLandingService(sections, activities, topics, scenarios))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/marketing/landing", nil)
	ctl.Get(c)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}
