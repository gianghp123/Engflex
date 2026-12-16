package responses

import (
	"time"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

type VideoPracticeStatus struct {
	Dictation bool `json:"dictation"`
	Shadowing bool `json:"shadowing"`
}

type VideoExerciseResponse struct {
	ID           string              `json:"id"`
	Slug         string              `json:"slug"`
	CategoryID   *string             `json:"categoryId"`
	Title        string              `json:"title"`
	Description  string              `json:"description"`
	VideoURL     string              `json:"videoUrl"`
	ThumbnailURL string              `json:"thumbnailUrl"`
	CEFRLevel    *enums.CEFR         `json:"cefrLevel"`
	Duration     float64             `json:"duration"`
	Status       enums.PublishStatus `json:"status"`
	CreatedAt    time.Time           `json:"createdAt"`
	UpdatedAt    time.Time           `json:"updatedAt"`

	Category    *VideoCategoryResponse    `json:"category,omitempty"`
	Transcripts []VideoTranscriptResponse `json:"transcripts,omitempty"`
	Practice    *VideoPracticeStatus      `json:"practice,omitempty"`
	// Usage is set only for an admin caller — the delete-impact block, same
	// convention as responses.LessonDetail.Usage.
	Usage []common.UsageItem `json:"usage,omitempty"`
}
