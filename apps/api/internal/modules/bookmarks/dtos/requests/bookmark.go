package requests

type ListBookmarks struct {
	LessonID        *string `form:"lessonId" binding:"omitempty,uuid"`
	VideoExerciseID *string `form:"videoExerciseId" binding:"omitempty,uuid"`
	StoryID         *string `form:"storyId" binding:"omitempty,uuid"`
	Kind            string  `form:"kind" binding:"omitempty,oneof=lesson video story"`
}

type SaveBookmark struct {
	LessonID        *string `json:"lessonId" binding:"omitempty,uuid"`
	VideoExerciseID *string `json:"videoExerciseId" binding:"omitempty,uuid"`
	StoryID         *string `json:"storyId" binding:"omitempty,uuid"`
}

type ListSavedLibrary struct {
	Kind     string `form:"kind" binding:"omitempty,oneof=lesson video story vocab"`
	Search   string `form:"q"`
	Page     int    `form:"page"`
	PageSize int    `form:"pageSize"`
}
