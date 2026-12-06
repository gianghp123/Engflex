package requests

import "engflex-api/internal/common/enums"

type CreateConversationReport struct {
	Category        enums.ConversationReportCategory `json:"category" binding:"required,oneof=session_error audio_problem billing other"`
	Message         string                           `json:"message" binding:"required,min=1,max=2000"`
	ClientEventID   string                           `json:"clientEventId" binding:"required,uuid"`
	ClientErrorCode string                           `json:"clientErrorCode" binding:"max=120"`
}

type ListConversationReports struct {
	Status enums.ConversationReportStatus `form:"status" json:"status" binding:"omitempty,oneof=open resolved dismissed"`
}

type ResolveConversationReport struct {
	Status    enums.ConversationReportStatus `json:"status" binding:"required,oneof=resolved dismissed"`
	AdminNote string                         `json:"adminNote" binding:"max=2000"`
	Refund    bool                           `json:"refund"`
}

type RefundConversation struct {
	Reason string `json:"reason" binding:"required,min=1,max=2000"`
}
