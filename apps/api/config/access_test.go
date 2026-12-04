package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadAccessConfigTimezone(t *testing.T) {
	t.Setenv("APP_TIMEZONE", "")
	assert.Equal(t, "Asia/Ho_Chi_Minh", LoadAccessConfig().Timezone)

	t.Setenv("APP_TIMEZONE", "Asia/Bangkok")
	assert.Equal(t, "Asia/Bangkok", LoadAccessConfig().Timezone)
}

func TestAccessConfigLocationFallsBackToUTC(t *testing.T) {
	loc := AccessConfig{Timezone: "Not/AZone"}.Location()
	require.NotNil(t, loc)
	assert.Equal(t, time.UTC, loc)
	assert.Equal(t, "Asia/Ho_Chi_Minh", AccessConfig{}.Location().String())
}
