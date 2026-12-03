//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestVoiceSettingsRow(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	settings := repositories.NewVoiceSettingRepository(tx)
	got, err := settings.Get(ctx)
	require.NoError(t, err)
	// 20261129120000_create_voice_settings.sql seeds the singleton at 15.
	assert.Equal(t, 15, got.FreeTalkMaxDurationMin)

	require.NoError(t, settings.Upsert(ctx, &models.VoiceSetting{
		ID: true, FreeTalkMaxDurationMin: 7, UpdatedBy: "admin_1",
	}))
	got, err = settings.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, 7, got.FreeTalkMaxDurationMin)
	assert.Equal(t, "admin_1", got.UpdatedBy)
}
