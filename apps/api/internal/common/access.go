package common

import "time"

// Launch constants for the entitlement system. The DTO validation limits
// must equal these values — access_consts_test.go guards the ones that
// cross into request binding.
const (
	// Free is the implicit default plan. These mirror the seeded
	// plan_feature_limits rows and are used only when the catalog cannot
	// be loaded at boot.
	DefaultFreeCredits = 20
)

const (
	// Reservation leases: a hold older than its lease is expired by the
	// sweeper; a crash can never block a user permanently.
	VoiceLeaseTTL  = 2 * time.Minute
	ReviewLeaseTTL = 5 * time.Minute
	// VoiceLiveStaleGrace extends a live conversation's max_duration_sec
	// before its conversation lease is stale. It exceeds the engine's 60s
	// WebRTC connecting timeout (the engine's max-duration timer starts at
	// on_client_connected) and matches the existing 5-minute stale-live
	// admin audit convention (ListStaleLive).
	VoiceLiveStaleGrace = 5 * time.Minute

	// Sweeper cadence and batch.
	SweeperInterval = time.Minute
	SweeperBatch    = 100

	// MaxPlanLimitValue caps what an admin may set any plan counter limit
	// to (request binding ceiling — see the admin PUT request DTO).
	MaxPlanLimitValue = 100000
)

const (
	// DefaultFreeTalkDurationMin is the seeded free-talk limit. Scenario
	// limits stay on scenarios.max_duration.
	DefaultFreeTalkDurationMin = 15
	// MaxFreeTalkDurationMin is the admin/UI ceiling for free talk.
	MaxFreeTalkDurationMin = 15
	// MaxScenarioDurationMin is the admin/UI ceiling for a scenario.
	MaxScenarioDurationMin = 10
	// MaxVoiceDurationMin is the engine/admin hard ceiling.
	MaxVoiceDurationMin = 60
	// MaxVoiceDurationSec is the engine/API hard cap.
	MaxVoiceDurationSec = 3600
)
