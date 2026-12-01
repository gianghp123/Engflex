package models

import (
	"time"

	"gorm.io/gorm"
)

// Comment is one message in a content item's discussion thread. The target is
// an exclusive arc: exactly one of LessonID, VideoExerciseID, StoryID or
// ExamTestID is set, enforced by chk_comments_one_target, and each points at
// a real row with ON DELETE CASCADE.
//
// Threading is exactly one level deep: a root has ParentID nil, a reply
// points at a root. Nothing stops the column from pointing at another reply,
// so the depth rule lives in the service — see CommentService.Create.
//
// This is the first model in the codebase to use gorm.DeletedAt. The reason
// is the failure mode: with a hand-rolled column, one query that forgets
// `deleted_at IS NULL` silently resurrects removed comments, whereas
// gorm.DeletedAt filters every read automatically and turns Delete() into
// the soft variant.
type Comment struct {
	ID              string         `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	LessonID        *string        `gorm:"type:uuid" json:"-"`
	VideoExerciseID *string        `gorm:"type:uuid" json:"-"`
	StoryID         *string        `gorm:"type:uuid" json:"-"`
	ExamTestID      *string        `gorm:"type:uuid" json:"-"`
	UserID          string         `gorm:"type:text;not null" json:"userId"`
	ParentID        *string        `gorm:"type:uuid" json:"parentId,omitempty"`
	Body            string         `gorm:"type:text;not null" json:"body"`
	CreatedAt       time.Time      `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time      `gorm:"autoUpdateTime" json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `json:"-"`

	// Replies is populated by the service for root comments only; it is not
	// a GORM association because the depth cap makes a single keyed query
	// cheaper than a preload per root.
	Replies []*Comment `gorm:"-" json:"replies,omitempty"`
}

func (Comment) TableName() string { return "comments" }
