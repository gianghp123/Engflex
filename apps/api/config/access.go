package config

import (
	"time"

	"engflex-api/internal/utils"
)

// AccessConfig holds the entitlement enforcement switch. It ships OFF at
// launch (spec §15): paid-AI enforcement starts in shadow mode (Decide runs
// and logs, nothing is reserved).
type AccessConfig struct {
	// Enforce gates paid AI actions on the access service (ACCESS_ENFORCE).
	// False = shadow mode: decisions are evaluated and logged, no hold.
	Enforce bool
	// Timezone is the location quota periods are cut in (APP_TIMEZONE).
	// Stored timestamps stay UTC; only period keys and resetAt use it.
	Timezone string
}

// LoadAccessConfig reads the access configuration from the environment.
func LoadAccessConfig() AccessConfig {
	return AccessConfig{
		Enforce:  utils.GetEnvBool("ACCESS_ENFORCE", false),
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
