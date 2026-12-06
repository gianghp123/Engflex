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

func TestConversationHistoryFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	user := "history_user_" + suffix

	// A dedicated persona-backed scenario keeps the nested mapping honest:
	// seed data may or may not link a persona, so the test owns its row.
	historyTopic := &models.ScenarioTopic{
		Slug: "history-topic-" + suffix, Name: "History Topic", Position: 0,
	}
	require.NoError(t, tx.Create(historyTopic).Error)
	historyPersona := &models.Persona{
		Name: "History Partner", RoleTitle: "Tutor", Gender: enums.GenderFemale,
	}
	require.NoError(t, tx.Create(historyPersona).Error)
	historyScenario := &models.Scenario{
		Slug: "history-scenario-" + suffix, TopicID: historyTopic.ID, PersonaID: &historyPersona.ID,
		Title: "History Scenario " + suffix, Objective: "greet the tutor",
		CEFRLevel: enums.ScenarioDifficultyB1, MaxDuration: 10,
		Details: models.ScenarioDetail{}, Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(historyScenario).Error)
	mk := func(mode enums.ConversationMode, scenarioID *string, startedAt time.Time) *models.Conversation {
		conv := &models.Conversation{
			UserID: user, Mode: mode, ScenarioID: scenarioID,
			Status: enums.ConversationStatusEnded, StartedAt: startedAt,
		}
		require.NoError(t, tx.Create(conv).Error)
		turn := &models.ConversationTurn{
			ConversationID: conv.ID, Position: 1, Role: enums.TurnRoleUser, Text: "hello",
		}
		require.NoError(t, tx.Create(turn).Error)
		return conv
	}
	mk(enums.ConversationModeFreeTalk, nil, time.Now().Add(-24*time.Hour))
	mk(enums.ConversationModeRoleplay, &historyScenario.ID, time.Now().Add(-48*time.Hour))

	repo := repositories.NewConversationRepository(tx)
	free, err := repo.ListByUser(ctx, user, repositories.ConversationHistoryFilter{
		Mode: enums.ConversationModeFreeTalk, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, free, 1)
	assert.Equal(t, enums.ConversationModeFreeTalk, free[0].Mode)

	from := time.Now().Add(-36 * time.Hour)
	recent, err := repo.ListByUser(ctx, user, repositories.ConversationHistoryFilter{
		From: &from, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, enums.ConversationModeFreeTalk, recent[0].Mode)

	scenarioRows, err := repo.ListByUser(ctx, user, repositories.ConversationHistoryFilter{
		ScenarioID: &historyScenario.ID, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, scenarioRows, 1)
	assert.Equal(t, enums.ConversationModeRoleplay, scenarioRows[0].Mode)
	// The silent-copy guard: the roleplay row must carry the joined scenario
	// and its nested persona, not just the foreign key.
	require.NotNil(t, scenarioRows[0].Scenario, "Scenario must join the history row")
	assert.Equal(t, historyScenario.ID, scenarioRows[0].Scenario.ID)
	assert.Equal(t, "History Scenario "+suffix, scenarioRows[0].Scenario.Title)
	require.NotNil(t, scenarioRows[0].Scenario.Persona, "Scenario.Persona must join the history row")
	assert.Equal(t, "History Partner", scenarioRows[0].Scenario.Persona.Name)

	total, err := repo.CountByUser(ctx, user, repositories.ConversationHistoryFilter{})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
