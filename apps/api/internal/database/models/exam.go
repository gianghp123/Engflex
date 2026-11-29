package models

import (
	"time"

	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/exams/ielts"
	"engflex-api/internal/exams/toeic"
)

// ExamTest represents a complete, ready-to-take examination test (e.g. TOEIC full test).
// Its question tree, audio/image assets, transcripts, and answer key live in Content (jsonb).
type ExamTest struct {
	ID         string             `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CategoryID string             `gorm:"type:uuid;not null" json:"categoryId"`
	SourceKey  string             `gorm:"type:text;not null;uniqueIndex" json:"sourceKey"`
	Slug       string             `gorm:"type:text;not null;uniqueIndex" json:"slug"`
	Title      string             `gorm:"type:text;not null" json:"title"`
	Skill      *enums.ExamSkill   `gorm:"type:text" json:"skill,omitempty"`
	SubType    *enums.ExamSubType `gorm:"type:text" json:"subType,omitempty"`
	Content    datatypes.JSON     `gorm:"type:jsonb;not null" json:"content"`
	// Status keeps a half-authored test out of the learner catalogue. A
	// test only reaches published once its content parses, so the reader
	// side can assume a published row is well-formed.
	Status enums.PublishStatus `gorm:"type:text;not null;default:draft" json:"status"`
	// Origin separates admin-authored rows from imported ones. It exists
	// for the source_key namespace rule: an admin row's key is always
	// "admin:<uuid>", so re-importing the same Study4 source can never
	// collide with something typed in the admin UI.
	Origin             enums.ExamOrigin `gorm:"type:text;not null;default:import" json:"origin"`
	ParsedContent      *toeic.Content   `gorm:"-" json:"-"`
	ParsedIeltsContent *ielts.Content   `gorm:"-" json:"-"`
	CreatedAt          time.Time        `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt          time.Time        `gorm:"autoUpdateTime" json:"updatedAt"`

	Category *ExamCategory `gorm:"->;foreignKey:CategoryID;references:ID" json:"category,omitempty"`
}

func (ExamTest) TableName() string { return "exam_tests" }

// ExamTestCatalog extends the same test graph with live catalog metadata.
// It is read directly by GORM; no layer rebuilds an ExamTest from a row shape.
type ExamTestCatalog struct {
	ExamTest        `gorm:"embedded"`
	AttemptsCount   int64 `gorm:"->"`
	DurationMinutes int   `gorm:"-"`
}
