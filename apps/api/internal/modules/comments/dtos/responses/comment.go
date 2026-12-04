package responses

import (
	"time"
)

// Comment is one entry in a thread. Replies is populated for roots only —
// threading is capped at one level, so a reply never carries its own.
type Comment struct {
	ID              string         `json:"id"`
	LessonID        *string        `json:"lessonId,omitempty"`
	VideoExerciseID *string        `json:"videoExerciseId,omitempty"`
	StoryID         *string        `json:"storyId,omitempty"`
	ExamTestID      *string        `json:"examTestId,omitempty"`
	UserID          string         `json:"userId"`
	ParentID        *string        `json:"parentId,omitempty"`
	Body            string         `json:"body"`
	Author          *CommentAuthor `json:"author,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	Replies         []Comment      `json:"replies,omitempty"`
}

// CommentAuthor is display-only. It is resolved from Clerk at read time
// rather than stored, so a rename shows up on old comments; nil when the
// lookup failed, which the client renders as a fallback avatar and name.
type CommentAuthor struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl,omitempty"`
}
