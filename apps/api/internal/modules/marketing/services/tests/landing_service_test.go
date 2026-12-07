package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/marketing/services"
)

func TestLandingCatalogComposition(t *testing.T) {
	sections := repomocks.NewMockLessonSectionRepository(t)
	activities := repomocks.NewMockLessonActivityRepository(t)
	topics := repomocks.NewMockScenarioTopicRepository(t)
	scenarios := repomocks.NewMockScenarioRepository(t)

	sections.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).
		Return([]*models.LessonSection{
			{CEFRBand: enums.CEFRA1, Units: []*models.Lesson{
				{Slug: "a1-one", Title: "A1 one"},
				{Slug: "a1-two", Title: "A1 two"},
			}},
			{CEFRBand: enums.CEFRB2, Units: []*models.Lesson{
				{Slug: "b2-one", Title: "B2 one"},
			}},
		}, nil).Once()
	activities.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(42), nil).Once()
	topics.EXPECT().ListWithCounts(mock.Anything).Return([]*models.ScenarioTopicCatalog{
		{ScenarioTopic: models.ScenarioTopic{Slug: "food", Name: "Food & Drink", ShortName: "Food & drink"}, ScenarioCount: 2},
		{ScenarioTopic: models.ScenarioTopic{Slug: "empty", Name: "Empty", ShortName: "Empty"}, ScenarioCount: 0},
	}, nil).Once()
	scenarios.EXPECT().ListPublishedLevels(mock.Anything).
		Return([]enums.ScenarioDifficulty{enums.ScenarioDifficultyA1, enums.ScenarioDifficultyB1}, nil).Once()

	svc := services.NewLandingService(sections, activities, topics, scenarios)
	out, err := svc.Get(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 3, out.Lessons.Total)
	assert.Equal(t, 42, out.Lessons.Questions)
	require.Len(t, out.Lessons.Levels, 2)
	assert.Equal(t, enums.CEFRA1, out.Lessons.Levels[0].CEFR)
	require.Len(t, out.Lessons.Levels[0].Units, 2)
	assert.Equal(t, "A1 one", out.Lessons.Levels[0].Units[0].Title)
	assert.Equal(t, enums.CEFRB2, out.Lessons.Levels[1].CEFR)

	assert.Equal(t, 2, out.Scenarios.Total)
	require.Len(t, out.Scenarios.Topics, 1, "zero-count topics are omitted")
	assert.Equal(t, "food", out.Scenarios.Topics[0].Slug)
	assert.Equal(t, 2, out.Scenarios.Topics[0].Count)
	assert.Equal(t, []enums.ScenarioDifficulty{
		enums.ScenarioDifficultyA1, enums.ScenarioDifficultyB1,
	}, out.Scenarios.Levels)
}

func TestLandingCatalogEmptyIsNotNil(t *testing.T) {
	sections := repomocks.NewMockLessonSectionRepository(t)
	activities := repomocks.NewMockLessonActivityRepository(t)
	topics := repomocks.NewMockScenarioTopicRepository(t)
	scenarios := repomocks.NewMockScenarioRepository(t)

	sections.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).
		Return([]*models.LessonSection{}, nil).Once()
	activities.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(0), nil).Once()
	topics.EXPECT().ListWithCounts(mock.Anything).Return([]*models.ScenarioTopicCatalog{}, nil).Once()
	scenarios.EXPECT().ListPublishedLevels(mock.Anything).Return([]enums.ScenarioDifficulty{}, nil).Once()

	svc := services.NewLandingService(sections, activities, topics, scenarios)
	out, err := svc.Get(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, out.Lessons.Total)
	assert.Equal(t, 0, out.Lessons.Questions)
	assert.Equal(t, 0, out.Scenarios.Total)
	assert.NotNil(t, out.Lessons.Levels)
	assert.NotNil(t, out.Scenarios.Topics)
	assert.NotNil(t, out.Scenarios.Levels)
}

func TestLandingCatalogFailuresAre503(t *testing.T) {
	boom := errors.New("boom")

	tests := []struct {
		name  string
		setup func(*repomocks.MockLessonSectionRepository, *repomocks.MockLessonActivityRepository, *repomocks.MockScenarioTopicRepository, *repomocks.MockScenarioRepository)
	}{
		{
			name: "sections",
			setup: func(s *repomocks.MockLessonSectionRepository, _ *repomocks.MockLessonActivityRepository, _ *repomocks.MockScenarioTopicRepository, _ *repomocks.MockScenarioRepository) {
				s.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).Return(nil, boom).Once()
			},
		},
		{
			name: "questions",
			setup: func(s *repomocks.MockLessonSectionRepository, a *repomocks.MockLessonActivityRepository, _ *repomocks.MockScenarioTopicRepository, _ *repomocks.MockScenarioRepository) {
				s.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).Return([]*models.LessonSection{}, nil).Once()
				a.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(0), boom).Once()
			},
		},
		{
			name: "topics",
			setup: func(s *repomocks.MockLessonSectionRepository, a *repomocks.MockLessonActivityRepository, t *repomocks.MockScenarioTopicRepository, _ *repomocks.MockScenarioRepository) {
				s.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).Return([]*models.LessonSection{}, nil).Once()
				a.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(0), nil).Once()
				t.EXPECT().ListWithCounts(mock.Anything).Return(nil, boom).Once()
			},
		},
		{
			name: "levels",
			setup: func(s *repomocks.MockLessonSectionRepository, a *repomocks.MockLessonActivityRepository, t *repomocks.MockScenarioTopicRepository, r *repomocks.MockScenarioRepository) {
				s.EXPECT().ListWithUnits(mock.Anything, repositories.LessonUnitFilter{}, false).Return([]*models.LessonSection{}, nil).Once()
				a.EXPECT().CountCheckableQuestions(mock.Anything).Return(int64(0), nil).Once()
				t.EXPECT().ListWithCounts(mock.Anything).Return([]*models.ScenarioTopicCatalog{}, nil).Once()
				r.EXPECT().ListPublishedLevels(mock.Anything).Return(nil, boom).Once()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sections := repomocks.NewMockLessonSectionRepository(t)
			activities := repomocks.NewMockLessonActivityRepository(t)
			topics := repomocks.NewMockScenarioTopicRepository(t)
			scenarios := repomocks.NewMockScenarioRepository(t)
			tt.setup(sections, activities, topics, scenarios)

			svc := services.NewLandingService(sections, activities, topics, scenarios)
			out, err := svc.Get(context.Background())

			require.Error(t, err)
			var appErr *common.AppError
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, http.StatusServiceUnavailable, appErr.Status)
			assert.Nil(t, out)
		})
	}
}
