package responses

import (
	"encoding/json"
	"time"

	"engflex-api/internal/common/enums"
)

// AuthoringTest is the admin view of a test: the raw content document,
// answer keys and explanations included.
//
// Separate from TestDetail on purpose — that one deliberately strips
// correctKey, explanation and vietnameseText down to part counts so a
// learner cannot read the answers out of the catalogue response. Widening
// it would leak the exam.
type AuthoringTest struct {
	ID         string              `json:"id"`
	CategoryID string              `json:"categoryId"`
	SourceKey  string              `json:"sourceKey"`
	Slug       string              `json:"slug"`
	Title      string              `json:"title"`
	Skill      *enums.ExamSkill    `json:"skill,omitempty"`
	SubType    *enums.ExamSubType  `json:"subType,omitempty"`
	Status     enums.PublishStatus `json:"status"`
	Origin     enums.ExamOrigin    `json:"origin"`
	Content    json.RawMessage     `json:"content"`
	// ValidationError is what the content validator currently objects to,
	// empty when the document is publishable. Advisory while drafting:
	// the validator accepts nothing short of a complete exam, so a test
	// being written is expected to fail it.
	ValidationError string    `json:"validationError,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
