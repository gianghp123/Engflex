package responses

import (
	"time"

	"engflex-api/internal/common"
)

// VocabularyCategoryResponse is the GET /vocabulary-categories/:id shape.
// Usage is set only for an admin caller — the delete-impact block, same
// convention as responses.LessonDetail.Usage.
type VocabularyCategoryResponse struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	CreatedAt   time.Time          `json:"createdAt"`
	UpdatedAt   time.Time          `json:"updatedAt"`
	Usage       []common.UsageItem `json:"usage,omitempty"`
}
