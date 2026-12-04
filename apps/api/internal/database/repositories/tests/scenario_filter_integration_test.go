//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestScenarioFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	topic := &models.ScenarioTopic{
		Slug: "filter-topic-" + suffix, Name: "Filter Topic", Position: 0,
	}
	require.NoError(t, tx.Create(topic).Error)

	mk := func(name string, level enums.ScenarioDifficulty, status enums.PublishStatus) *models.Scenario {
		scenario := &models.Scenario{
			Slug:        "filter-scenario-" + suffix + "-" + name,
			TopicID:     topic.ID,
			Title:       "filter " + suffix + " " + name,
			Objective:   "hotel check-in " + name,
			CEFRLevel:   level,
			MaxDuration: 10,
			Details:     models.ScenarioDetail{},
			Status:      status,
		}
		require.NoError(t, tx.Create(scenario).Error)
		return scenario
	}
	mk("draft", enums.ScenarioDifficultyB1, enums.PublishStatusDraft)
	mk("published-b1", enums.ScenarioDifficultyB1, enums.PublishStatusPublished)
	mk("published-b2", enums.ScenarioDifficultyB2, enums.PublishStatusPublished)

	repo := repositories.NewScenarioRepository(tx)
	topicID := topic.ID

	learner, err := repo.List(ctx, repositories.ScenarioFilter{
		Search: suffix, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, learner, 2)
	for _, scenario := range learner {
		assert.Equal(t, enums.PublishStatusPublished, scenario.Status)
	}

	draft, err := repo.List(ctx, repositories.ScenarioFilter{
		TopicID: &topicID, Search: suffix, Status: enums.PublishStatusDraft, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, draft, 1)
	assert.Equal(t, enums.PublishStatusDraft, draft[0].Status)

	b1, err := repo.List(ctx, repositories.ScenarioFilter{
		Search: suffix, CEFR: enums.ScenarioDifficultyB1, Limit: 10,
	})
	require.NoError(t, err)
	assert.Len(t, b1, 2)

	// The published predicate wins over a draft status request.
	forced, err := repo.List(ctx, repositories.ScenarioFilter{
		Search: suffix, CEFR: enums.ScenarioDifficultyB1,
		Status: enums.PublishStatusDraft, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, forced, 1)
	assert.Equal(t, enums.PublishStatusPublished, forced[0].Status)

	total, err := repo.Count(ctx, repositories.ScenarioFilter{
		TopicID: &topicID, Search: suffix,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
}
