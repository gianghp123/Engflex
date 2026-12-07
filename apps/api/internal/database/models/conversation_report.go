package models

import (
	"time"

	"engflex-api/internal/common/enums"
)

// ConversationReport is one user-submitted failure report. It is kept after
// the conversation row is deleted so support can still refund the charge.
type ConversationReport struct {
	ID              string                           `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID          string                           `gorm:"not null;uniqueIndex:idx_conversation_reports_user_event" json:"userId"`
	ConversationID  string                           `gorm:"type:uuid;not null" json:"conversationId"`
	ClientEventID   string                           `gorm:"not null;uniqueIndex:idx_conversation_reports_user_event" json:"clientEventId"`
	Category        enums.ConversationReportCategory `gorm:"not null;type:text" json:"category"`
	Message         string                           `gorm:"not null" json:"message"`
	ClientErrorCode string                           `gorm:"not null;default:''" json:"clientErrorCode"`
	Status          enums.ConversationReportStatus   `gorm:"not null;type:text" json:"status"`
	AdminNote       string                           `gorm:"not null;default:''" json:"adminNote"`
	RefundedCredits int                              `gorm:"not null;default:0" json:"refundedCredits"`
	ResolvedBy      *string                          `json:"resolvedBy,omitempty"`
	ResolvedAt      *time.Time                       `json:"resolvedAt,omitempty"`
	CreatedAt       time.Time                        `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time                        `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (ConversationReport) TableName() string { return "conversation_reports" }
