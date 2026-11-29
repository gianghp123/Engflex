package models

import "time"

// VoiceSetting is the single-row voice-session settings. FreeTalkMaxDurationMin
// is the free-talk limit in minutes; scenario limits stay on scenarios.
type VoiceSetting struct {
	ID                     bool      `gorm:"primaryKey;default:true" json:"id"`
	FreeTalkMaxDurationMin int       `gorm:"not null;default:5" json:"freeTalkMaxDurationMin"`
	UpdatedAt              time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
	UpdatedBy              string    `gorm:"not null;default:system" json:"updatedBy"`
}

func (VoiceSetting) TableName() string { return "voice_settings" }
