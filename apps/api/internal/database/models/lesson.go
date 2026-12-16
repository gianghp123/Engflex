package models

import (
	"database/sql/driver"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// Lesson is one curriculum unit on the path (membership via SectionID;
// the section's CEFR band is the grouping key, not a level on the lesson).
// Per-part content lives in lesson_activities.config.
type Lesson struct {
	ID          string              `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug        string              `gorm:"not null" json:"slug"`
	Title       string              `gorm:"not null" json:"title"`
	SectionID   string              `gorm:"type:uuid;not null" json:"sectionId"`
	CEFRLevel   enums.CEFR          `gorm:"column:cefr_level;not null" json:"cefrLevel"`
	Description string              `gorm:"not null;default:''" json:"description"`
	Details     LessonDetails       `gorm:"type:jsonb;not null;default:'{}'" json:"details"`
	Status      enums.PublishStatus `gorm:"not null;default:draft" json:"status"`
	// PartsTotal is a computed count filled by the service after the batch
	// refs read; it is never a column (see "-").
	PartsTotal int `gorm:"-" json:"-"`
	// Usage is the admin delete-impact block (activities/bookmarks/comments
	// that would be affected) — filled by the service only for an admin
	// caller, never a column, same pattern as PartsTotal.
	Usage      []common.UsageItem `gorm:"-" json:"-"`
	Section    *LessonSection     `gorm:"->;foreignKey:SectionID;references:ID" json:"section,omitempty"`
	Activities []*LessonActivity  `gorm:"->;foreignKey:LessonID;references:ID" json:"activities,omitempty"`
	CreatedAt  time.Time          `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time          `gorm:"autoUpdateTime" json:"updatedAt"`
	// DeletedAt makes Delete() archive instead of destroy (B4): GORM turns
	// a bare Delete into an UPDATE that sets this column and auto-filters
	// deleted_at IS NULL on every subsequent read. The attempts-exist
	// guard moves to an explicit service-layer count because this UPDATE
	// never trips the attempts FK's ON DELETE RESTRICT.
	DeletedAt gorm.DeletedAt `json:"-"`
}

func (Lesson) TableName() string { return "lessons" }

// LessonDetails is the typed view over lessons.details (jsonb). It mirrors
// responses.LessonDetails field for field, so utils.Map copies the document
// whole when the lessons module lands.
type LessonDetails struct {
	EstimatedDurationMin *int                `json:"estimatedDurationMin"`
	AcousticTargetPct    *int                `json:"acousticTargetPct"`
	CoverImageURL        string              `json:"coverImageUrl"`
	Skill                *enums.ActivityType `json:"skill"`
}

// GormDataType pins the column type for migrations handled outside GORM.
func (LessonDetails) GormDataType() string { return "jsonb" }

// Value marshals the document for writes.
func (d LessonDetails) Value() (driver.Value, error) { return jsonbValue(d) }

// Scan decodes the column on reads; a broken blob leaves the zero value.
func (d *LessonDetails) Scan(value any) error {
	jsonbScan(value, d)
	return nil
}
