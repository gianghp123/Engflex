package config

import (
	"time"

	"engflex-api/internal/utils"
)

// AccessConfig holds the entitlement settings. Paid-AI enforcement is always
// on: consumers fail closed when the policy or usage store is unavailable.
// Admin bypass is the only unmetered path (spec §5.5).
type AccessConfig struct {
	// Timezone is the location quota periods are cut in (APP_TIMEZONE).
	// Stored timestamps stay UTC; only period keys and resetAt use it.
	Timezone string
}

// LoadAccessConfig reads the access configuration from the environment.
func LoadAccessConfig() AccessConfig {
	return AccessConfig{
		Timezone: utils.GetEnv("APP_TIMEZONE", "Asia/Ho_Chi_Minh"),
	}
}

// Location parses Timezone, falling back to UTC when the configured value
// is invalid. The caller logs the fallback once at boot (spec §7.4).
func (c AccessConfig) Location() *time.Location {
	tz := c.Timezone
	if tz == "" {
		tz = "Asia/Ho_Chi_Minh"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC
	}
	return loc
}
