// Package responses contains wire-only exam DTOs. Taking types intentionally
// exclude all answer-bearing and translated fields.
package responses

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// TestDetail is the GET /exam-tests/:id shape. Usage is set only for an
// admin caller — the delete-impact block, same convention as
// responses.LessonDetail.Usage.
type TestDetail struct {
	AttemptsCount      int64                 `json:"attemptsCount"`
	DurationMinutes    int                   `json:"durationMinutes"`
	ID                 string                `json:"id"`
	CategoryID         string                `json:"categoryId"`
	Slug               string                `json:"slug"`
	Title              string                `json:"title"`
	Skill              *enums.ExamSkill      `json:"skill,omitempty"`
	SubType            *enums.ExamSubType    `json:"subType,omitempty"`
	ParsedContent      *ContentMetadata      `json:"content,omitempty"`
	ParsedIeltsContent *IeltsContentMetadata `json:"ieltsContent,omitempty"`
	Category           *CategoryReference    `json:"category"`
	Usage              []common.UsageItem    `json:"usage,omitempty"`
}

type TestMetadata struct {
	AttemptsCount   int64              `json:"attemptsCount"`
	DurationMinutes int                `json:"durationMinutes"`
	ID              string             `json:"id"`
	CategoryID      string             `json:"categoryId"`
	Slug            string             `json:"slug"`
	Title           string             `json:"title"`
	Skill           *enums.ExamSkill   `json:"skill,omitempty"`
	SubType         *enums.ExamSubType `json:"subType,omitempty"`
	// Status is always "published" for a learner, who cannot see anything
	// else; it is here for the admin listing, which asks for drafts too.
	Status             enums.PublishStatus   `json:"status"`
	ParsedContent      *ContentMetadata      `json:"content,omitempty"`
	ParsedIeltsContent *IeltsContentMetadata `json:"ieltsContent,omitempty"`
}
type ContentMetadata struct {
	Parts []PartMetadata `json:"parts"`
}
type PartMetadata struct {
	PartNumber    int    `json:"partNumber"`
	Section       string `json:"section"`
	QuestionCount int    `json:"questionCount"`
}

type TakingContent struct {
	SchemaVersion string       `json:"schemaVersion"`
	CollectionID  string       `json:"collectionId"`
	TestID        string       `json:"testId"`
	TestNumber    int          `json:"testNumber"`
	Title         string       `json:"title"`
	AudioAssetID  string       `json:"audioAssetId"`
	Assets        []Asset      `json:"assets"`
	Parts         []TakingPart `json:"parts"`
}
type Asset struct {
	SourceID string `json:"sourceId"`
	SHA256   string `json:"sha256"`
}
type TakingPart struct {
	PartNumber int          `json:"partNumber"`
	Section    string       `json:"section"`
	Items      []TakingItem `json:"items"`
}
type TakingItem struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Questions     []TakingQuestion `json:"questions"`
	Passages      []TakingPassage  `json:"passages"`
	ItemAudio     *AudioRange      `json:"itemAudio"`
	StimulusAudio *AudioRange      `json:"stimulusAudio"`
	Media         []TakingBlock    `json:"media"`
}
type AudioRange struct {
	AssetID   string   `json:"assetId"`
	StartTime *float64 `json:"startTime"`
	EndTime   *float64 `json:"endTime"`
}
type TakingPassage struct {
	ID     string        `json:"id"`
	Format *string       `json:"format"`
	Blocks []TakingBlock `json:"blocks"`
}
type TakingBlock struct {
	ID      string     `json:"id"`
	Type    string     `json:"type"`
	Text    *string    `json:"text"`
	Rows    [][]string `json:"rows" tstype:"string[][] | null"`
	Inline  []Inline   `json:"inline"`
	AssetID *string    `json:"assetId"`
}
type Inline struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Text       *string `json:"text"`
	QuestionID *string `json:"questionId"`
}
type TakingQuestion struct {
	ID             string   `json:"id"`
	QuestionNumber int      `json:"questionNumber"`
	Stem           *string  `json:"stem"`
	Options        []Option `json:"options"`
	TargetIDs      []string `json:"targetIds"`
}
type Option struct {
	Key  string  `json:"key"`
	Text *string `json:"text"`
}

// ReviewContent must only be mapped after authorization and completion.
type ReviewContent struct {
	SchemaVersion string       `json:"schemaVersion"`
	CollectionID  string       `json:"collectionId"`
	TestID        string       `json:"testId"`
	TestNumber    int          `json:"testNumber"`
	Title         string       `json:"title"`
	AudioAssetID  string       `json:"audioAssetId"`
	Assets        []Asset      `json:"assets"`
	Parts         []ReviewPart `json:"parts"`
}
type ReviewPart struct {
	PartNumber int          `json:"partNumber"`
	Section    string       `json:"section"`
	Items      []ReviewItem `json:"items"`
}
type ReviewItem struct {
	ID            string           `json:"id"`
	Type          string           `json:"type"`
	Questions     []ReviewQuestion `json:"questions"`
	Passages      []ReviewPassage  `json:"passages"`
	Transcript    []Transcript     `json:"transcript"`
	ItemAudio     *AudioRange      `json:"itemAudio"`
	StimulusAudio *AudioRange      `json:"stimulusAudio"`
	Media         []ReviewBlock    `json:"media"`
}
type ReviewPassage struct {
	ID     string        `json:"id"`
	Format *string       `json:"format"`
	Blocks []ReviewBlock `json:"blocks"`
}
type ReviewBlock struct {
	ID             string     `json:"id"`
	Type           string     `json:"type"`
	Text           *string    `json:"text"`
	Rows           [][]string `json:"rows" tstype:"string[][] | null"`
	Inline         []Inline   `json:"inline"`
	AssetID        *string    `json:"assetId"`
	VietnameseText *string    `json:"vietnameseText"`
}
type Transcript struct {
	ID             string  `json:"id"`
	Role           string  `json:"role"`
	Speaker        *string `json:"speaker"`
	OptionKey      *string `json:"optionKey"`
	Text           string  `json:"text"`
	VietnameseText *string `json:"vietnameseText"`
}
type ReviewQuestion struct {
	ID             string       `json:"id"`
	QuestionNumber int          `json:"questionNumber"`
	Stem           *string      `json:"stem"`
	Options        []Option     `json:"options"`
	CorrectKey     *string      `json:"correctKey"`
	Explanation    *string      `json:"explanation"`
	VietnameseText *string      `json:"vietnameseText"`
	Vocabulary     []Vocabulary `json:"vocabulary"`
	TargetIDs      []string     `json:"targetIds"`
}
type Vocabulary struct {
	Word    *string `json:"word"`
	POS     *string `json:"pos"`
	Meaning *string `json:"meaning"`
	Raw     *string `json:"raw"`
}
type Result struct {
	Revision     int      `json:"revision"`
	Answers      []Answer `json:"answers"`
	CorrectCount *int     `json:"correctCount"`
	AccuracyPct  *float64 `json:"accuracyPct"`
	ScaledScore  *float64 `json:"scaledScore"`
	BandScore    *float64 `json:"bandScore,omitempty"`
}
type Answer struct {
	QuestionID   string   `json:"questionId"`
	SelectedKey  *string  `json:"selectedKey"`
	SelectedKeys []string `json:"selectedKeys,omitempty" tstype:"string[] | null"`
	TextValue    *string  `json:"textValue,omitempty" tstype:"string | null"`
	Flagged      bool     `json:"flagged"`
}
