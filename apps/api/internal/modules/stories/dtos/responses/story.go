package responses

import (
	"time"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// PresignedStoryUpload hands the browser a one-time URL to PUT the file
// directly to MinIO, plus the final same-origin media URL to save on the
// story once that PUT succeeds.
type PresignedStoryUpload struct {
	UploadURL string `json:"uploadUrl"`
	URL       string `json:"url"`
}

type StorySentence struct {
	ID             string  `json:"id"`
	StoryID        string  `json:"storyId"`
	Sequence       int     `json:"sequence"`
	EnglishText    string  `json:"englishText"`
	VietnameseText string  `json:"vietnameseText"`
	ImageURL       *string `json:"imageUrl,omitempty"`
	StartTimestamp float64 `json:"startTimestamp"`
	EndTimestamp   float64 `json:"endTimestamp"`
}

type StoryItem struct {
	ID              string              `json:"id"`
	Slug            string              `json:"slug"`
	Title           string              `json:"title"`
	TitleVietnamese *string             `json:"titleVietnamese"`
	CEFRLevel       *enums.CEFR         `json:"cefrLevel"`
	Topic           string              `json:"topic"`
	ThumbnailURL    *string             `json:"thumbnailUrl"`
	AudioURL        string              `json:"audioUrl"`
	Duration        float64             `json:"duration"`
	Status          enums.PublishStatus `json:"status"`
	CreatedAt       time.Time           `json:"createdAt"`
}

// StoryDetail is the GET /stories/:id shape. Usage is set only for an
// admin caller — the delete-impact block, same convention as
// responses.LessonDetail.Usage.
type StoryDetail struct {
	ID              string              `json:"id"`
	Slug            string              `json:"slug"`
	Title           string              `json:"title"`
	TitleVietnamese *string             `json:"titleVietnamese"`
	CEFRLevel       *enums.CEFR         `json:"cefrLevel"`
	Topic           string              `json:"topic"`
	ThumbnailURL    *string             `json:"thumbnailUrl"`
	AudioURL        string              `json:"audioUrl"`
	Duration        float64             `json:"duration"`
	Status          enums.PublishStatus `json:"status"`
	Sentences       []*StorySentence    `json:"sentences"`
	CreatedAt       time.Time           `json:"createdAt"`
	Usage           []common.UsageItem  `json:"usage,omitempty"`
}
