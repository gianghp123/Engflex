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

// PresignImportTOEICLocal is step 1 of the browser folder-import flow:
// content.json travels here so the server can enumerate assets and hand
// back a presigned upload URL for each — the images/audio files themselves
// never pass through the API.
type PresignImportTOEICLocal struct {
	CategorySlug  string `json:"categorySlug" binding:"required"`
	CategoryTitle string `json:"categoryTitle" binding:"required"`
	TestSlug      string `json:"testSlug" binding:"required"`
	// swaggertype/tstype: see CreateExamTest.Content above.
	Content json.RawMessage `json:"content" binding:"required" swaggertype:"object" tstype:"unknown"`
}

// ConfirmImportAsset pairs one content.json asset with the MinIO key the
// browser uploaded it to in step 1's presigned URL.
type ConfirmImportAsset struct {
	SourceID  string `json:"sourceId" binding:"required"`
	ObjectKey string `json:"objectKey" binding:"required"`
}

// ConfirmImportTOEICLocal is step 2: every asset has been PUT directly to
// MinIO, so the server verifies each one's real bytes hash to what
// content.json declares (it never saw the bytes in transit) before
// rewriting asset ids and creating the draft test.
type ConfirmImportTOEICLocal struct {
	CategorySlug  string               `json:"categorySlug" binding:"required"`
	CategoryTitle string               `json:"categoryTitle" binding:"required"`
	TestSlug      string               `json:"testSlug" binding:"required"`
	Content       json.RawMessage      `json:"content" binding:"required" swaggertype:"object" tstype:"unknown"`
	Assets        []ConfirmImportAsset `json:"assets" binding:"required,min=1,dive"`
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
