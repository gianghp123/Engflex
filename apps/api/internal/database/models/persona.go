package models

import (
	"time"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// Persona is an AI conversation partner ("Sarah", Hiring director).
// The display name is joined onto turns via scenario -> persona.
// Gender selects the TTS voice (MALE_VOICE_ID / FEMALE_VOICE_ID).
type Persona struct {
	ID          string       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name        string       `gorm:"not null" json:"name"`
	RoleTitle   string       `gorm:"column:role_title;not null" json:"roleTitle"`
	Personality *string      `json:"personality"`
	Style       *string      `json:"style"`
	Objective   *string      `json:"objective"`
	Gender      enums.Gender `gorm:"not null;default:female" json:"gender"`
	DefaultCEFR *enums.CEFR  `gorm:"column:default_cefr" json:"defaultCefr"`
	CreatedAt   time.Time    `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time    `gorm:"autoUpdateTime" json:"updatedAt"`

	// Usage is the admin delete-impact block (scenarios that would be
	// orphaned) — filled by the service only for an admin caller, never a
	// column, same pattern as Lesson.Usage.
	Usage []common.UsageItem `gorm:"-" json:"-"`
}

func (Persona) TableName() string { return "personas" }
