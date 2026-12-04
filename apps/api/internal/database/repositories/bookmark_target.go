package repositories

import (
	"engflex-api/internal/common"
)

type BookmarkTarget struct {
	LessonID        *string
	VideoExerciseID *string
	StoryID         *string
}

func (t BookmarkTarget) Validate() error {
	n := 0
	for _, id := range []*string{t.LessonID, t.VideoExerciseID, t.StoryID} {
		if id != nil {
			n++
		}
	}
	if n != 1 {
		return &common.InvalidIDError{Name: "bookmark target"}
	}
	return nil
}

func (t BookmarkTarget) Column() (string, string) {
	switch {
	case t.LessonID != nil:
		return "lesson_id", *t.LessonID
	case t.VideoExerciseID != nil:
		return "video_exercise_id", *t.VideoExerciseID
	case t.StoryID != nil:
		return "story_id", *t.StoryID
	default:
		return "", ""
	}
}

func (t BookmarkTarget) Empty() bool {
	return t.LessonID == nil && t.VideoExerciseID == nil && t.StoryID == nil
}
