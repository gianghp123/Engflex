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
	// swaggertype is required: swag cannot resolve json.RawMessage and
	// fails the whole doc generation without it. The document is an
	// opaque blob to both generators — its shape is owned by
	// toeic.Content / ielts.Content, which the validator checks.
	Content json.RawMessage `json:"content" swaggertype:"object" tstype:"unknown"`
	// ValidationError is what the content validator currently objects to,
	// empty when the document is publishable. Advisory while drafting:
	// the validator accepts nothing short of a complete exam, so a test
	// being written is expected to fail it.
	ValidationError string    `json:"validationError,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// UploadedExamMedia is returned after uploading an audio or image asset for an
// exam test to MinIO. SourceID and SHA256 plug directly into the exam content's
// assets array; URL is the same-origin media forward path for previewing.
type UploadedExamMedia struct {
	SourceID string `json:"sourceId"`
	SHA256   string `json:"sha256"`
	Type     string `json:"type"`
	URL      string `json:"url"`
}

// PresignedImportAsset is one content.json asset's upload target — the
// browser PUTs that asset's file bytes directly to uploadUrl.
type PresignedImportAsset struct {
	SourceID    string `json:"sourceId"`
	ObjectKey   string `json:"objectKey"`
	UploadURL   string `json:"uploadUrl"`
	ContentType string `json:"contentType"`
}

// PresignedImport is the folder-import flow's step-1 response: one
// presigned upload target per asset content.json declares.
type PresignedImport struct {
	TestID string                 `json:"testId"`
	Title  string                 `json:"title"`
	Assets []PresignedImportAsset `json:"assets"`
}
