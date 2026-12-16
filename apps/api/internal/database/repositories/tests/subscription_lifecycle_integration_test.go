//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestSubscriptionLifecycleSweepsAndCancels(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewSubscriptionRepository(tx)

	past := time.Now().UTC().Add(-time.Hour)
	stale := &models.Subscription{UserID: "sweep_user", Plan: "1m", Status: "active", ExpiresAt: &past}
	require.NoError(t, repo.Create(ctx, stale))

	n, err := repo.MarkExpired(ctx, time.Now().UTC())
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, int64(1))

	got, err := repo.GetByID(ctx, stale.ID)
	require.NoError(t, err)
	require.Equal(t, "expired", string(got.Status))

	m, err := repo.CancelAllActive(ctx, "sweep_user")
	require.NoError(t, err)
	require.Equal(t, int64(0), m)
}

// CancelAllActive cancels live rows, and MarkExpired leaves future-expiry
// rows untouched: the sweeper must only retire past-expiry actives.
// GetCoveringByUserID resolves the subscription whose started/expires
// window owns the quota cycle at `at`: the older row before a stacked
// upgrade starts, the new row once its window begins.
func TestSubscriptionCoveringWindow(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewSubscriptionRepository(tx)
	user := "cover_user_" + time.Now().UTC().Format("20060102150405.000000000")
	now := time.Now().UTC()
	aStart := now.AddDate(0, 0, -10)
	aEnd := now.AddDate(0, 0, 10)
	bStart := aEnd
	bEnd := now.AddDate(0, 0, 60)
	a := &models.Subscription{UserID: user, Plan: "1m", Status: "active", StartedAt: &aStart, ExpiresAt: &aEnd}
	b := &models.Subscription{UserID: user, Plan: "3m", Status: "active", StartedAt: &bStart, ExpiresAt: &bEnd}
	require.NoError(t, repo.Create(ctx, a))
	require.NoError(t, repo.Create(ctx, b))

	got, err := repo.GetCoveringByUserID(ctx, user, now)
	require.NoError(t, err)
	require.Equal(t, a.ID, got.ID, "the older subscription covers the current instant")
	got, err = repo.GetCoveringByUserID(ctx, user, now.AddDate(0, 0, 20))
	require.NoError(t, err)
	require.Equal(t, b.ID, got.ID, "the stacked subscription covers after its start")
	_, err = repo.GetCoveringByUserID(ctx, user, now.AddDate(0, 0, -20))
	require.ErrorIs(t, err, gorm.ErrRecordNotFound, "no row covers before either window")

	active, err := repo.ListActiveByUserID(ctx, user)
	require.NoError(t, err)
	require.Len(t, active, 2)
	require.Equal(t, a.ID, active[0].ID, "timeline starts with the covering row")
	require.Equal(t, b.ID, active[1].ID, "future stacked row follows chronologically")
}

func TestSubscriptionLifecycleCancelAndExpiryGuards(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewSubscriptionRepository(tx)
	user := "sweep_guard_" + time.Now().UTC().Format("20060102150405.000000000")

	future := time.Now().UTC().Add(30 * 24 * time.Hour)
	live1 := &models.Subscription{UserID: user, Plan: "1m", Status: "active", ExpiresAt: &future}
	live2 := &models.Subscription{UserID: user, Plan: "3m", Status: "active", ExpiresAt: &future}
	require.NoError(t, repo.Create(ctx, live1))
	require.NoError(t, repo.Create(ctx, live2))

	// A future-expiry active row is not expired by the sweeper.
	n, err := repo.MarkExpired(ctx, time.Now().UTC())
	require.NoError(t, err)
	_ = n
	got, err := repo.GetByID(ctx, live1.ID)
	require.NoError(t, err)
	require.Equal(t, "active", string(got.Status), "a future-expiry active row stays active")

	// Cancelling clears both live rows for this user.
	cancelled, err := repo.CancelAllActive(ctx, user)
	require.NoError(t, err)
	require.Equal(t, int64(2), cancelled, "both active rows for the user are cancelled")
	for _, id := range []string{live1.ID, live2.ID} {
		got, err := repo.GetByID(ctx, id)
		require.NoError(t, err)
		require.Equal(t, "cancelled", string(got.Status))
	}
}
