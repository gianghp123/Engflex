package models

import (
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

type Story struct {
	ID              string              `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug            string              `gorm:"type:text;not null" json:"slug"`
	Title           string              `gorm:"type:text;not null" json:"title"`
	TitleVietnamese *string             `gorm:"type:text" json:"titleVietnamese"`
	CEFRLevel       *enums.CEFR         `gorm:"column:cefr_level" json:"cefrLevel"`
	Topic           string              `gorm:"type:text;not null;default:'general'" json:"topic"`
	ThumbnailURL    *string             `gorm:"type:text" json:"thumbnailUrl"`
	AudioURL        string              `gorm:"type:text;not null" json:"audioUrl"`
	Duration        float64             `gorm:"type:double precision;not null;default:0" json:"duration"`
	Status          enums.PublishStatus `gorm:"not null;default:draft" json:"status"`
	CreatedAt       time.Time           `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time           `gorm:"autoUpdateTime" json:"updatedAt"`

	// Sentences is the child timeline, loaded with stories. gorm:"->" marks it read-only.
	Sentences []*StorySentence `gorm:"->;foreignKey:StoryID;references:ID" json:"sentences,omitempty"`

	// Usage is the admin delete-impact block (sentences/bookmarks/comments
	// that would be affected) — filled by the service only for an admin
	// caller, never a column, same pattern as Lesson.Usage.
	Usage []common.UsageItem `gorm:"-" json:"-"`

	// DeletedAt makes Delete() archive instead of destroy (B5): stories
	// have no attempts concept, so delete always archives — sentences/
	// bookmarks/comments survive instead of cascading away.
	DeletedAt gorm.DeletedAt `json:"-"`
}

func (Story) TableName() string { return "stories" }
