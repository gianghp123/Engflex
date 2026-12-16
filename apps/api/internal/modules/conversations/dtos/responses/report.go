package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

type ConversationReport struct {
	ID              string                           `json:"id"`
	UserID          string                           `json:"userId"`
	ConversationID  string                           `json:"conversationId"`
	Category        enums.ConversationReportCategory `json:"category"`
	Message         string                           `json:"message"`
	ClientErrorCode string                           `json:"clientErrorCode"`
	Status          enums.ConversationReportStatus   `json:"status"`
	AdminNote       string                           `json:"adminNote"`
	ResolvedBy      *string                          `json:"resolvedBy,omitempty"`
	ResolvedAt      *time.Time                       `json:"resolvedAt,omitempty"`
	CreatedAt       time.Time                        `json:"createdAt"`
}

type SessionAttention struct {
	ID             string                   `json:"id"`
	UserID         string                   `json:"userId"`
	Mode           enums.ConversationMode   `json:"mode"`
	Status         enums.ConversationStatus `json:"status"`
	StartedAt      time.Time                `json:"startedAt"`
	MaxDurationSec int                      `json:"maxDurationSec"`
}
