package models

import (
	"time"

	"engflex-api/internal/common"
)

// VideoCategory is the content-format taxonomy of video_exercises
// ("trailer", "podcast", ...). Author-owned.
type VideoCategory struct {
	ID        string           `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug      string           `gorm:"not null" json:"slug"`
	Name      string           `gorm:"not null" json:"name"`
	CreatedAt time.Time        `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time        `gorm:"autoUpdateTime" json:"updatedAt"`
	Videos    []*VideoExercise `gorm:"->;foreignKey:CategoryID;references:ID" json:"videos,omitempty"`

	// Usage is the admin delete-impact block (exercises that would be
	// orphaned) — filled by the service only for an admin caller, never a
	// column, same pattern as Lesson.Usage.
	Usage []common.UsageItem `gorm:"-" json:"-"`
}

func (VideoCategory) TableName() string { return "video_categories" }

// VideoCategoryCatalog keeps the category identity with its live catalog count.
// Aggregate columns belong to this read model, so ordinary relation joins never
// attempt to select them from the physical video_categories table.
type VideoCategoryCatalog struct {
	VideoCategory `gorm:"embedded"`
	VideoCount    int64 `gorm:"->"`
}
