//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestConversationDurationSnapshot(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	conversations := repositories.NewConversationRepository(tx)
	conv := &models.Conversation{
		UserID: "it_duration",
		Mode:   enums.ConversationModeFreeTalk,
		Status: enums.ConversationStatusPending,
	}
	require.NoError(t, conversations.Create(ctx, conv))
	affected, err := conversations.SetSpeechStart(ctx, conv.ID, "engine-it", 420, []byte(`{"sessionId":"engine-it"}`))
	require.NoError(t, err)
	assert.Equal(t, int64(1), affected)
	stored, err := conversations.GetByID(ctx, conv.ID)
	require.NoError(t, err)
	assert.Equal(t, 420, stored.MaxDurationSec)
}
