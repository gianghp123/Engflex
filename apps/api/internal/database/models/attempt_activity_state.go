package models

import (
	"time"

	"gorm.io/datatypes"
)

// AttemptActivityState is one activity's in-flight state inside a lesson
// attempt. It is deliberately separate from attempts.result: presence here
// never means the part is complete.
type AttemptActivityState struct {
	AttemptID  string         `gorm:"type:uuid;primaryKey" json:"attemptId"`
	ActivityID string         `gorm:"type:uuid;primaryKey" json:"activityId"`
	State      datatypes.JSON `gorm:"type:jsonb;not null;default:'{}'" json:"state"`
	CreatedAt  time.Time      `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time      `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (AttemptActivityState) TableName() string { return "attempt_activity_states" }
