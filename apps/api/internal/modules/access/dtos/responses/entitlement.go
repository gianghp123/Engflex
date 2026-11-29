// Package responses holds the access module's wire DTOs (tygo inputs).
package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

// CounterView is one metered resource's state for the UI (spec §10).
// ResetAt is the first instant the period rolls over, RFC3339; omitted for
// never-resetting total periods (the UI shows "no reset" instead).
type CounterView struct {
	Limit     int        `json:"limit"`
	Used      int        `json:"used"`
	Reserved  int        `json:"reserved"`
	Remaining int        `json:"remaining"`
	ResetAt   *time.Time `json:"resetAt,omitempty"`
}

// ActionCost is one metered action's price for confirm dialogs and pricing.
type ActionCost struct {
	Action  enums.AccessAction `json:"action"`
	Credits int                `json:"credits"`
}

// MyEntitlements is the GET /premium/me body (spec §10): the caller's plan
// plus both metered counter views.
type MyEntitlements struct {
	Plan      enums.PlanKey `json:"plan"`
	ExpiresAt *time.Time    `json:"expiresAt"`
	Credits   CounterView   `json:"credits"`
	Voice     CounterView   `json:"voice"`
	Costs     []ActionCost  `json:"costs"`
}
