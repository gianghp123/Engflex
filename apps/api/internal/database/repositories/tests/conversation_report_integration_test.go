//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestConversationReportLifecycle(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	user := "it_report_" + uuid.NewString()
	convID := uuid.NewString()
	eventID := uuid.NewString()
	repo := repositories.NewConversationReportRepository(tx)

	first := &models.ConversationReport{
		UserID: user, ConversationID: convID, ClientEventID: eventID,
		Category: enums.ConversationReportCategorySessionError,
		Message:  "no audio after the first offer",
		Status:   enums.ConversationReportStatusOpen,
	}
	require.NoError(t, repo.Create(ctx, first))

	got, err := repo.GetByClientEvent(ctx, user, eventID)
	require.NoError(t, err)
	assert.Equal(t, first.ID, got.ID)

	admin := "admin_1"
	resolved, err := repo.Resolve(ctx, first.ID, enums.ConversationReportStatusResolved, "refunded", admin, 5)
	require.NoError(t, err)
	assert.Equal(t, enums.ConversationReportStatusResolved, resolved.Status)
	assert.Equal(t, 5, resolved.RefundedCredits)

	// A second resolve cannot move a non-open report.
	_, err = repo.Resolve(ctx, first.ID, enums.ConversationReportStatusDismissed, "", admin, 0)
	require.ErrorIs(t, err, repositories.ErrConversationReportNotOpen)

	list, err := repo.List(ctx, repositories.ConversationReportFilter{
		Status: enums.ConversationReportStatusResolved, Limit: 10,
	})
	require.NoError(t, err)
	require.NotEmpty(t, list)

	// The unique (user_id, client_event_id) guard rejects a second insert.
	// This is last because Postgres aborts the whole transaction on the
	// constraint violation; any query after it would hit 25P02.
	require.Error(t, repo.Create(ctx, &models.ConversationReport{
		UserID: user, ConversationID: convID, ClientEventID: eventID,
		Category: enums.ConversationReportCategoryOther,
		Message:  "duplicate", Status: enums.ConversationReportStatusOpen,
	}))
}
