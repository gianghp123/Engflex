package models

import (
	"time"
)

// Bookmark is the "Save for later" state for lessons, videos, or stories.
// Exclusive arc: exactly one of LessonID, VideoExerciseID, StoryID is set.
type Bookmark struct {
	ID              string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"-"`
	UserID          string    `gorm:"type:text;not null" json:"userId"`
	LessonID        *string   `gorm:"type:uuid" json:"lessonId,omitempty"`
	VideoExerciseID *string   `gorm:"type:uuid" json:"videoExerciseId,omitempty"`
	StoryID         *string   `gorm:"type:uuid" json:"storyId,omitempty"`
	Note            *string   `json:"note"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (Bookmark) TableName() string { return "bookmarks" }
