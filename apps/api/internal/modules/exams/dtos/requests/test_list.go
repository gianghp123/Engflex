package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListExamTests filters the per-category exam-test catalogue.
type ListExamTests struct {
	common.ListParams `tstype:",extends"`
	PublishStatus     enums.PublishStatus `form:"publishStatus" json:"publishStatus" binding:"omitempty,oneof=draft published"`
	Skill             enums.ExamSkill     `form:"skill" json:"skill" binding:"omitempty,oneof=reading listening writing speaking full"`
	SubType           enums.ExamSubType   `form:"subType" json:"subType" binding:"omitempty,oneof=academic general_training"`
}
