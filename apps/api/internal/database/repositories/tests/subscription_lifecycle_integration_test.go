//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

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
