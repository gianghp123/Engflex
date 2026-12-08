package models

import (
	"time"

	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
)

// AIOutput is one cached paid AI result (spec §6.4). The
// (attempt_id, kind, language) triple is unique: re-opening a generated
// review or plan in a cached language is free — the charge happened once.
type AIOutput struct {
	ID             string             `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID         string             `gorm:"not null" json:"userId"`
	AttemptID      string             `gorm:"type:uuid;not null" json:"attemptId"`
	Kind           enums.AIOutputKind `gorm:"not null" json:"kind"`
	Language       string             `gorm:"not null;default:'English'" json:"language"`
	SchemaVersion  int                `gorm:"not null;default:1" json:"schemaVersion"`
	Payload        datatypes.JSON     `gorm:"type:jsonb;not null" json:"payload"`
	CreditsCharged int                `gorm:"not null;default:0" json:"creditsCharged"`
	CreatedAt      time.Time          `gorm:"autoCreateTime" json:"createdAt"`
}

func (AIOutput) TableName() string { return "ai_outputs" }
