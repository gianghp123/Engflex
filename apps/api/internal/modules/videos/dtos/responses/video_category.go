package responses

import (
	"time"

	"engflex-api/internal/common"
)

// VideoCategoryResponse is the GET /video-categories/:id shape. Usage is set
// only for an admin caller — the delete-impact block, same convention as
// responses.LessonDetail.Usage.
type VideoCategoryResponse struct {
	ID        string             `json:"id"`
	Slug      string             `json:"slug"`
	Name      string             `json:"name"`
	CreatedAt time.Time          `json:"createdAt"`
	UpdatedAt time.Time          `json:"updatedAt"`
	Usage     []common.UsageItem `json:"usage,omitempty"`
}

type VideoCategoryPreview struct {
	ID         string                  `json:"id"`
	Slug       string                  `json:"slug"`
	Name       string                  `json:"name"`
	VideoCount int64                   `json:"videoCount"`
	Videos     []VideoExerciseResponse `json:"videos"`
}
