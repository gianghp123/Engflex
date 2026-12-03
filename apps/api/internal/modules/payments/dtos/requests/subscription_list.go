package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListSubscriptions filters the admin-wide subscription view.
type ListSubscriptions struct {
	common.ListParams `tstype:",extends"`
	Status            enums.SubscriptionStatus `form:"status" json:"status" binding:"omitempty,oneof=pending active expired cancelled failed"`
	Plan              enums.SubscriptionPlan   `form:"plan" json:"plan" binding:"omitempty,oneof=1m 3m 12m"`
}
