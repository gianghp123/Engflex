// Package responses holds the access module's wire DTOs (tygo inputs).
package responses

import (
	"time"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// AdminPlanLimits is the GET /admin/premium/limits body: the whole catalog.
type AdminPlanLimits []*models.PlanFeatureLimit

// AdminUsageCounter is one metered counter's raw state for the admin user
// detail page — unlike UsageCounterView (the learner's /premium/usage
// view), this has no plan limit/remaining computed in since the admin is
// inspecting raw ledger state, not "what can this user still do".
type AdminUsageCounter struct {
	CounterKey enums.CounterKind `json:"counterKey"`
	PeriodKey  string            `json:"periodKey"`
	Used       int               `json:"used"`
	Reserved   int               `json:"reserved"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}

// AdminUsageEvent is one settled/reserved charge row for the admin user
// detail page's history tail.
type AdminUsageEvent struct {
	ID         string                 `json:"id"`
	CounterKey enums.CounterKind      `json:"counterKey"`
	PeriodKey  string                 `json:"periodKey"`
	Action     enums.AccessAction     `json:"action"`
	Amount     int                    `json:"amount"`
	Status     enums.UsageEventStatus `json:"status"`
	RefType    enums.UsageRefType     `json:"refType"`
	RefID      string                 `json:"refId"`
	CreatedAt  time.Time              `json:"createdAt"`
	SettledAt  *time.Time             `json:"settledAt"`
}

// UserUsage is the admin usage lookup (spec §8.6).
type UserUsage struct {
	Counters []AdminUsageCounter `json:"counters"`
	Events   []AdminUsageEvent   `json:"events"`
}

// CreditGrantResult reports how many credits were added to the current period.
type CreditGrantResult struct {
	GrantedCredits int `json:"grantedCredits"`
}
