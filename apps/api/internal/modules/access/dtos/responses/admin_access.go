// Package responses holds the access module's wire DTOs (tygo inputs).
package responses

import (
	"engflex-api/internal/database/models"
)

// AdminPlanLimits is the GET /admin/premium/limits body: the whole catalog.
type AdminPlanLimits []*models.PlanFeatureLimit

// UserUsage is the admin usage lookup (spec §8.6).
type UserUsage struct {
	Counters []*models.UsageCounter `json:"counters"`
	Events   []*models.UsageEvent   `json:"events"`
}

// CreditRefundResult reports how many credits were actually returned.
type CreditRefundResult struct {
	RefundedCredits int `json:"refundedCredits"`
}
