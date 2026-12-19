package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/scenarios/controllers"
	"engflex-api/internal/modules/scenarios/services"
)

var scenarioDifficultyLevels = []enums.ScenarioDifficulty{
	enums.ScenarioDifficultyA1,
	enums.ScenarioDifficultyA2,
	enums.ScenarioDifficultyB1,
	enums.ScenarioDifficultyB1Plus,
	enums.ScenarioDifficultyB2,
	enums.ScenarioDifficultyC1,
}

// Every stored scenario difficulty (the seeded catalog spans A1–B1) must be
// accepted by the admin mutation binding; the old B1+/B2/C1 oneof 400'd every
// edit of a seeded scenario.
func TestScenarioUpdateAcceptsEveryDifficulty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	scenarioID := "7c000001-0000-4000-8000-000000000001"

	for _, level := range scenarioDifficultyLevels {
		t.Run(string(level), func(t *testing.T) {
			scenarios := repomocks.NewMockScenarioRepository(t)
			scenarios.On("GetByID", mock.Anything, scenarioID).
				Return(publishedScenario(scenarioID), nil).Once()
			scenarios.On("Update", mock.Anything, mock.Anything).Return(nil).Once()
			svc := services.NewScenarioService(scenarios, repomocks.NewMockScenarioTopicRepository(t))
			ctl := controllers.NewScenarioController(svc, accessservices.DefaultCreditCostReader{})
			r := gin.New()
			r.PUT("/scenarios/:id", ctl.Update)

			req := httptest.NewRequest(
				http.MethodPut,
				"/scenarios/"+scenarioID,
				strings.NewReader(fmt.Sprintf(`{"cefrLevel":%q}`, level)),
			)
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		})
	}
}

// The learner catalog filter must accept the same full difficulty range.
func TestScenarioTopicsPreviewAcceptsEveryDifficulty(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, level := range scenarioDifficultyLevels {
		t.Run(string(level), func(t *testing.T) {
			topics := repomocks.NewMockScenarioTopicRepository(t)
			topics.On("ListWithPreview", mock.Anything, mock.MatchedBy(func(f repositories.ScenarioTopicPreviewFilter) bool {
				return f.Difficulty != nil &&
					*f.Difficulty == string(level) &&
					f.PreviewK == 3 &&
					f.OnlyPublished
			})).Return(nil, nil).Once()

			w := httptest.NewRecorder()
			newScenarioRouter(repomocks.NewMockScenarioRepository(t), topics).ServeHTTP(
				w,
				httptest.NewRequest(
					http.MethodGet,
					"/scenario-topics?difficulty="+url.QueryEscape(string(level)),
					nil,
				),
			)

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		})
	}
}
