package requests

import (
	"encoding/json"

	"engflex-api/internal/common/enums"
)

// CreateExamTest starts a new admin-authored test. sourceKey is absent on
// purpose: it is server-generated into the "admin:" namespace so a later
// re-import of the same Study4 source cannot collide with it.
type CreateExamTest struct {
	CategoryID string             `json:"categoryId" binding:"required,uuid"`
	Slug       string             `json:"slug" binding:"required,max=160"`
	Title      string             `json:"title" binding:"required,max=300"`
	Skill      *enums.ExamSkill   `json:"skill" binding:"omitempty,oneof=listening reading writing speaking"`
	SubType    *enums.ExamSubType `json:"subType" binding:"omitempty,oneof=academic general_training"`
	// Content is the whole question document, passed through unparsed.
	// Validation happens in the service against the same parser the
	// import scripts use, so the rules live in exactly one place.
	//
	// swaggertype is required: swag cannot resolve json.RawMessage and
	// fails doc generation outright without it.
	Content json.RawMessage `json:"content" binding:"required" swaggertype:"object" tstype:"unknown"`
}

// UpdateExamTest replaces the document wholesale. Part- or question-level
// endpoints were considered and rejected: the invariants are
// cross-document (question numbers 1-200 with no gaps, audio ranges
// non-decreasing across parts), so a narrower write would have to
// re-validate everything anyway.
type UpdateExamTest struct {
	Slug    string             `json:"slug" binding:"required,max=160"`
	Title   string             `json:"title" binding:"required,max=300"`
	Skill   *enums.ExamSkill   `json:"skill" binding:"omitempty,oneof=listening reading writing speaking"`
	SubType *enums.ExamSubType `json:"subType" binding:"omitempty,oneof=academic general_training"`
	Content json.RawMessage    `json:"content" binding:"required" swaggertype:"object" tstype:"unknown"`
}
