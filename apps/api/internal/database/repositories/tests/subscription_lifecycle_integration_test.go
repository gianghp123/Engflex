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
