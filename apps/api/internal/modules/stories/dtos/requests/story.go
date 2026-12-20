package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

type ListStories struct {
	common.ListParams `tstype:",extends"`
	CEFR              enums.CEFR          `form:"cefr" json:"cefr" binding:"omitempty,oneof=A1 A2 B1 B2 C1 C2"`
	Topic             string              `form:"topic" json:"topic" binding:"omitempty,max=100"`
	PublishStatus     enums.PublishStatus `form:"publishStatus" json:"publishStatus" binding:"omitempty,oneof=draft published"`
}

// BatchStories is the saved-tab payload: the client sends the bookmarked ids
// and gets back card rows in one round trip instead of one detail per
// bookmark. Capped at 100 so a large library pages in chunks.
type BatchStories struct {
	IDs []string `json:"ids" binding:"required,min=1,max=100,dive,uuid"`
}

// SentenceInput is one line of a story's reading timeline. No ID — every
// save replaces the whole set (see StoryRepository.ReplaceSentences), so
// the admin form just submits the full current set as one array.
type SentenceInput struct {
	Sequence       int     `json:"sequence"`
	EnglishText    string  `json:"englishText"`
	VietnameseText string  `json:"vietnameseText"`
	ImageURL       *string `json:"imageUrl"`
	StartTimestamp float64 `json:"startTimestamp"`
	EndTimestamp   float64 `json:"endTimestamp"`
}

// PresignStoryUpload is the only input the presign endpoint needs: the
// story slug (the asset is keyed under <slug>/assets/, the only stories-
// bucket prefix the public-read policy allows) and the original filename,
// purely to recover the extension for the storage key and to guess a
// content-type fallback. No file bytes travel through the API — the
// browser PUTs those straight to the presigned URL afterward.
type PresignStoryUpload struct {
	Slug     string `json:"slug" binding:"required"`
	Filename string `json:"filename" binding:"required"`
}

type CreateStory struct {
	Slug            string          `json:"slug"`
	Title           string          `json:"title"`
	TitleVietnamese *string         `json:"titleVietnamese"`
	CEFRLevel       *enums.CEFR     `json:"cefrLevel" binding:"omitempty,oneof=A1 A2 B1 B2 C1 C2"`
	Topic           string          `json:"topic"`
	ThumbnailURL    *string         `json:"thumbnailUrl"`
	AudioURL        string          `json:"audioUrl"`
	Duration        float64         `json:"duration"`
	Sentences       []SentenceInput `json:"sentences"`
}

// UpdateStory replaces every field below Status. Status is the one pointer
// field — optional, so a plain metadata edit never has to resend it
// (mirrors UpdateVideoExercise). Sentences is nil-vs-empty sensitive: a
// request that omits the key leaves the existing timeline untouched; `[]`
// clears it. See storyService.Update.
type UpdateStory struct {
	Slug            string               `json:"slug"`
	Title           string               `json:"title"`
	TitleVietnamese *string              `json:"titleVietnamese"`
	CEFRLevel       *enums.CEFR          `json:"cefrLevel" binding:"omitempty,oneof=A1 A2 B1 B2 C1 C2"`
	Topic           string               `json:"topic"`
	ThumbnailURL    *string              `json:"thumbnailUrl"`
	AudioURL        string               `json:"audioUrl"`
	Duration        float64              `json:"duration"`
	Status          *enums.PublishStatus `json:"status" binding:"omitempty,oneof=draft published"`
	Sentences       []SentenceInput      `json:"sentences,omitempty"`
}
