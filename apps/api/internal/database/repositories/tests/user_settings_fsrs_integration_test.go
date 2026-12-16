//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// The settings upsert's ON CONFLICT DoUpdates must carry the FSRS columns
// too: a second save that only changed retention/max interval would
// otherwise silently keep the old values. The CHECK constraints are pinned
// against the service bounds by the migration itself.
func TestUserSettingsFSRSParamsRoundTrip(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	user := fmt.Sprintf("it_settings_%d", time.Now().UnixNano())
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewUserSettingsRepository(tx)
	require.NoError(t, repo.Upsert(ctx, &models.UserSettings{
		UserID: user, NewPerDay: 20, ReviewsPerDay: 100,
		RequestRetention: 0.90, MaximumInterval: 36500,
	}))
	// Second save changes every field — the conflict update path.
	require.NoError(t, repo.Upsert(ctx, &models.UserSettings{
		UserID: user, NewPerDay: 30, ReviewsPerDay: 200,
		RequestRetention: 0.85, MaximumInterval: 365,
	}))

	got, err := repo.Get(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, 30, got.NewPerDay)
	assert.Equal(t, 200, got.ReviewsPerDay)
	assert.InDelta(t, 0.85, got.RequestRetention, 0.0001)
	assert.Equal(t, 365, got.MaximumInterval)

	t.Run("the DB CHECK rejects out-of-range retention", func(t *testing.T) {
		bad := db.Begin()
		require.NoError(t, bad.Error)
		t.Cleanup(func() { _ = bad.Rollback().Error })
		badRepo := repositories.NewUserSettingsRepository(bad)
		err := badRepo.Upsert(ctx, &models.UserSettings{
			UserID: user + "_bad", NewPerDay: 20, ReviewsPerDay: 100,
			RequestRetention: 0.50, MaximumInterval: 36500,
		})
		require.Error(t, err)
	})
}
