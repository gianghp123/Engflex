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

	var scenario models.Scenario
	require.NoError(t, tx.First(&scenario).Error)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	user := "history_user_" + suffix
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
	mk(enums.ConversationModeRoleplay, &scenario.ID, time.Now().Add(-48*time.Hour))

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
		ScenarioID: &scenario.ID, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, scenarioRows, 1)
	assert.Equal(t, enums.ConversationModeRoleplay, scenarioRows[0].Mode)

	total, err := repo.CountByUser(ctx, user, repositories.ConversationHistoryFilter{})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
