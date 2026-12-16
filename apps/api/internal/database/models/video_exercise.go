package models

import (
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// VideoExercise is one watchable video (the former video "lessons" stack).
// Its caption segments live in video_transcripts; category_id points at the
// content-format taxonomy (trailer, podcast, ...) in video_categories.
type VideoExercise struct {
	ID           string              `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug         string              `gorm:"type:text;not null" json:"slug"`
	CategoryID   *string             `gorm:"type:uuid" json:"categoryId"`
	Title        string              `gorm:"not null" json:"title"`
	Description  string              `gorm:"not null;default:''" json:"description"`
	VideoURL     string              `gorm:"not null" json:"videoUrl"`
	ThumbnailURL string              `json:"thumbnailUrl"`
	CEFRLevel    *enums.CEFR         `gorm:"column:cefr_level" json:"cefrLevel"`
	Duration     float64             `json:"duration"`
	Status       enums.PublishStatus `gorm:"not null;default:draft" json:"status"`
	CreatedAt    time.Time           `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt    time.Time           `gorm:"autoUpdateTime" json:"updatedAt"`

	// Read-only relations: Category joins in one round trip; Transcripts
	// loads via a second query (has-many must not use Joins).
	Category    *VideoCategory     `gorm:"->;foreignKey:CategoryID;references:ID" json:"category,omitempty"`
	Transcripts []*VideoTranscript `gorm:"->;foreignKey:VideoExerciseID;references:ID" json:"transcripts,omitempty"`

	// Usage is the admin delete-impact block (transcripts/deck-links/
	// bookmarks/comments that would be affected) — filled by the service
	// only for an admin caller, never a column, same pattern as Lesson.Usage.
	Usage []common.UsageItem `gorm:"-" json:"-"`

	// DeletedAt makes Delete() archive instead of destroy (B6): GORM turns
	// a bare Delete into an UPDATE that sets this column — the attempts-
	// exist guard moves to an explicit service-layer count because this
	// UPDATE never trips the attempts FK's ON DELETE RESTRICT.
	DeletedAt gorm.DeletedAt `json:"-"`
}

func (VideoExercise) TableName() string { return "video_exercises" }
