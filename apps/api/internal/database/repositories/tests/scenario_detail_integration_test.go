//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// TestScenarioDetailJoinRegression pins the physical-model split for
// scenario_topics: the joined Topic is a plain ScenarioTopic, so a select of
// a computed scenario_count column must never reach the physical table.
// This test fails on the old model (column Topic.scenario_count does not
// exist, SQLSTATE 42703) and passes after the read-model split.
func TestScenarioDetailJoinRegression(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	topic := &models.ScenarioTopic{
		Slug: "it-detail-topic-" + suffix, Name: "IT Detail Topic",
		ShortName: "IT detail", Position: 999,
	}
	require.NoError(t, tx.Create(topic).Error)

	scenario := &models.Scenario{
		Slug: "it-detail-scenario-" + suffix, TopicID: topic.ID,
		Title: "IT Detail Scenario", Objective: "order coffee",
		CEFRLevel: enums.ScenarioDifficultyB1, MaxDuration: 5,
		Details: models.ScenarioDetail{}, Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(scenario).Error)

	repo := repositories.NewScenarioRepository(tx)

	bySlug, err := repo.GetDetailBySlug(ctx, scenario.Slug)
	require.NoError(t, err)
	require.NotNil(t, bySlug)
	require.NotNil(t, bySlug.Topic, "Topic must join in one query")
	require.Equal(t, topic.ID, bySlug.Topic.ID)

	byID, err := repo.GetDetail(ctx, scenario.ID)
	require.NoError(t, err)
	require.NotNil(t, byID)
	require.NotNil(t, byID.Topic, "Topic must join in one query")
	require.Equal(t, topic.ID, byID.Topic.ID)
}
