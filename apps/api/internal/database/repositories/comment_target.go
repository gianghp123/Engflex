package repositories

import (
	"engflex-api/internal/common"
)

// CommentTarget names the content item a comment belongs to. It mirrors
// BookmarkTarget: exactly one of LessonID, VideoExerciseID, StoryID or
// ExamTestID must be set.
type CommentTarget struct {
	LessonID        *string
	VideoExerciseID *string
	StoryID         *string
	ExamTestID      *string
}

func (t CommentTarget) Validate() error {
	n := 0
	for _, id := range []*string{t.LessonID, t.VideoExerciseID, t.StoryID, t.ExamTestID} {
		if id != nil {
			n++
		}
	}
	if n != 1 {
		return &common.InvalidIDError{Name: "comment target"}
	}
	return nil
}

func (t CommentTarget) Column() (string, string) {
	switch {
	case t.LessonID != nil:
		return "lesson_id", *t.LessonID
	case t.VideoExerciseID != nil:
		return "video_exercise_id", *t.VideoExerciseID
	case t.StoryID != nil:
		return "story_id", *t.StoryID
	case t.ExamTestID != nil:
		return "exam_test_id", *t.ExamTestID
	default:
		return "", ""
	}
}
