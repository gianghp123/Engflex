package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListExamAttempts filters the caller's exam history. From/To are RFC3339
// strings parsed by the service; an empty bound means no bound.
type ListExamAttempts struct {
	common.ListParams `tstype:",extends"`
	Type              enums.ExamType      `form:"type" json:"type" binding:"omitempty,oneof=toeic ielts"`
	Status            enums.AttemptStatus `form:"status" json:"status" binding:"omitempty,oneof=in_progress completed abandoned"`
	From              string              `form:"from" json:"from"`
	To                string              `form:"to" json:"to"`
}
