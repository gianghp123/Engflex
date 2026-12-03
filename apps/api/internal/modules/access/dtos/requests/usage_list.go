package requests

import "engflex-api/internal/common/enums"

// ListUsage filters the caller's settled charge history. From/To are
// RFC3339 strings parsed by the service.
type ListUsage struct {
	Page     int                    `form:"page" json:"page"`
	PageSize int                    `form:"pageSize" json:"pageSize"`
	Action   enums.AccessAction     `form:"action" json:"action" binding:"omitempty,oneof=free_talk_start scenario_start exam_ai_review study_plan writing_score pronunciation"`
	Status   enums.UsageEventStatus `form:"status" json:"status" binding:"omitempty,oneof=committed reserved"`
	From     string                 `form:"from" json:"from"`
	To       string                 `form:"to" json:"to"`
}
