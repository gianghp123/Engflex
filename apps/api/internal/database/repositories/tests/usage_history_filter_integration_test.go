//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestUsageHistoryFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	user := "usage_user_" + suffix
	mk := func(action enums.AccessAction, status enums.UsageEventStatus, createdAt time.Time) *models.UsageEvent {
		event := &models.UsageEvent{
			ReservationID: uuid.NewString(), UserID: user,
			CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-12",
			Action: action, Amount: 1, Status: status,
			IdempotencyKey: suffix + "-" + string(action) + "-" + string(status),
			RefType:        enums.UsageRefTypeConversation, RefID: "ref-" + suffix,
			CreatedAt: createdAt,
		}
		require.NoError(t, tx.Create(event).Error)
		return event
	}
	mk(enums.AccessActionFreeTalkStart, enums.UsageEventStatusCommitted, time.Now().Add(-24*time.Hour))
	mk(enums.AccessActionScenarioStart, enums.UsageEventStatusReserved, time.Now().Add(-48*time.Hour))
	mk(enums.AccessActionScenarioStart, enums.UsageEventStatusReleased, time.Now().Add(-12*time.Hour))

	repo := repositories.NewUsageEventRepository(tx)
	defaultStatuses := []enums.UsageEventStatus{enums.UsageEventStatusCommitted, enums.UsageEventStatusReserved}
	rows, err := repo.ListHistory(ctx, user, repositories.UsageEventFilter{
		Statuses: defaultStatuses, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	for _, row := range rows {
		assert.NotEqual(t, enums.UsageEventStatusReleased, row.Status)
	}

	freeTalk, err := repo.ListHistory(ctx, user, repositories.UsageEventFilter{
		Statuses: defaultStatuses, Action: enums.AccessActionFreeTalkStart, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, freeTalk, 1)
	assert.Equal(t, enums.AccessActionFreeTalkStart, freeTalk[0].Action)

	from := time.Now().Add(-36 * time.Hour)
	recent, err := repo.ListHistory(ctx, user, repositories.UsageEventFilter{
		Statuses: defaultStatuses, From: &from, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, enums.UsageEventStatusCommitted, recent[0].Status)

	total, err := repo.CountHistory(ctx, user, repositories.UsageEventFilter{Statuses: defaultStatuses})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
