//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestSettleReservedByKeys(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	user := "it_settle_" + uuid.NewString()
	convID := uuid.NewString()
	base := "conversation:" + convID
	key := base + ":ai_credit"

	require.NoError(t, tx.WithContext(ctx).Create(&models.UsageEvent{
		ReservationID:  uuid.NewString(),
		UserID:         user,
		CounterKey:     enums.CounterKindAICredit,
		PeriodKey:      "2026-12",
		Action:         enums.AccessActionFreeTalkStart,
		Amount:         5,
		Status:         enums.UsageEventStatusReserved,
		IdempotencyKey: key,
		RefType:        enums.UsageRefTypeConversation,
		RefID:          convID,
	}).Error)

	repo := repositories.NewUsageEventRepository(tx)
	byRef, err := repo.GetByRef(ctx, enums.UsageRefTypeConversation, convID)
	require.NoError(t, err)
	require.Equal(t, key, byRef.IdempotencyKey)

	rows, err := repo.SettleReservedByKeys(ctx, user, []string{key}, enums.UsageEventStatusCommitted)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, enums.UsageEventStatusCommitted, rows[0].Status)

	// A second call is a no-op: the row is no longer reserved.
	rows, err = repo.SettleReservedByKeys(ctx, user, []string{key}, enums.UsageEventStatusCommitted)
	require.NoError(t, err)
	require.Empty(t, rows)
}

// TestSettleWithoutCounterRowReportsDrift pins fault F6: a settle that
// matches zero counter rows must report repositories.ErrCounterDrift, never
// a silent no-op that lets the ledger and the counters diverge.
func TestSettleWithoutCounterRowReportsDrift(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	counters := repositories.NewUsageCounterRepository(db)
	// No counter row exists for ghost_user: Commit/Release/Refund must
	// report drift, not a silent no-op.
	require.ErrorIs(t, counters.Commit(ctx, "ghost_user", enums.CounterKindAICredit, "2026-12", 5), repositories.ErrCounterDrift)
	require.ErrorIs(t, counters.Release(ctx, "ghost_user", enums.CounterKindAICredit, "2026-12", 5), repositories.ErrCounterDrift)
	require.ErrorIs(t, counters.Refund(ctx, "ghost_user", enums.CounterKindAICredit, "2026-12", 5), repositories.ErrCounterDrift)
}
