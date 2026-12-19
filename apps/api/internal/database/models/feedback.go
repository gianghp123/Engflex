package models

import (
	"database/sql/driver"
	"strings"
	"time"

	"engflex-api/internal/common/enums"
)

// Feedback is the per-turn coaching record: one row per conversation turn.
// turn_id is the FK; the unique key is the turn. user_id is denormalized so
// "all my feedback" and "delete my data" stay answerable without a join.
type Feedback struct {
	ID      string       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	UserID  string       `gorm:"not null" json:"userId"`
	TurnID  string       `gorm:"not null" json:"turnId"`
	Payload TurnFeedback `gorm:"type:jsonb;not null" json:"payload"`
	// Language is the internal analysis cache key: the resolved English name of
	// the locale plus the prompt-version suffix ("English:v3"; legacy rows are
	// "English" or ""). DisplayLanguage strips the suffix for the wire; the
	// stored key itself never crosses. AnalysisCount counts actual LLM
	// generations for this turn; cache hits never increment it.
	Language      string    `gorm:"column:language;not null;default:''" json:"language"`
	AnalysisCount int       `gorm:"column:analysis_count;not null;default:0" json:"analysisCount"`
	TextHash      string    `gorm:"column:text_hash;not null;default:''" json:"textHash"`
	CreatedAt     time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (Feedback) TableName() string { return "feedbacks" }

// DisplayLanguage is the prose language without the cache-version suffix.
// An empty legacy key is the default English brief.
func (f Feedback) DisplayLanguage() string {
	if i := strings.Index(f.Language, ":v"); i >= 0 {
		return f.Language[:i]
	}
	if f.Language == "" {
		return "English"
	}
	return f.Language
}

// AnalysisSpan is one problematic span: the smallest meaningful unit,
// located by exact substring plus 1-based occurrence.
type AnalysisSpan struct {
	Text       string           `json:"text"`
	Occurrence int              `json:"occurrence"`
	Status     enums.SpanStatus `json:"status" jsonschema:"enum=incorrect,enum=awkward"`
	ErrorType  enums.ErrorType  `json:"errorType" jsonschema:"enum=verb_tense,enum=subject_verb_agreement,enum=article,enum=preposition,enum=plural,enum=word_order,enum=spelling,enum=punctuation,enum=lexical_choice,enum=collocation,enum=other"`
	Correction string           `json:"correction"`
	Reason     string           `json:"reason"`
}

// Relevance judges whether a learner turn answers its conversation context.
type Relevance struct {
	Status enums.RelevanceStatus `json:"status" jsonschema:"enum=relevant,enum=partially_relevant,enum=off_topic,enum=not_applicable"`
	Reason *string               `json:"reason"`
}

// Alternative is one better phrasing or answer with its reason.
type Alternative struct {
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

// SpanAlternatives holds the singular alternatives: language preserves the
// learner's meaning, contextual answers the conversation better. Nil means
// not produced.
type SpanAlternatives struct {
	Language   *Alternative `json:"language"`
	Contextual *Alternative `json:"contextual"`
}

// TurnFeedback is the typed view over feedbacks.payload (jsonb) for
// conversation turns: the corrected text, the language spans, the relevance
// verdict, the alternatives, and the tip. It mirrors responses.TurnFeedback
// field for field, so utils.Map copies the whole document in one call.
//
// Its json names are camelCase, unlike models.ScenarioDetail's snake_case:
// the scenario blob was seeded with snake_case keys, while this one was
// always written from the wire DTO, whose keys are camelCase.
type TurnFeedback struct {
	Corrected    string           `json:"corrected"`
	Spans        []AnalysisSpan   `json:"spans"`
	Relevance    Relevance        `json:"relevance"`
	Alternatives SpanAlternatives `json:"alternatives"`
	Tip          string           `json:"tip"`
}

// GormDataType pins the column type for migrations handled outside GORM.
func (TurnFeedback) GormDataType() string { return "jsonb" }

// Value marshals the document for writes.
func (f TurnFeedback) Value() (driver.Value, error) { return jsonbValue(f) }

// Scan decodes the column on reads; a broken blob leaves the zero value.
func (f *TurnFeedback) Scan(value any) error {
	jsonbScan(value, f)
	return nil
}
