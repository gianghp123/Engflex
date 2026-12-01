package requests

type ListComments struct {
	LessonID        *string `form:"lessonId" binding:"omitempty,uuid"`
	VideoExerciseID *string `form:"videoExerciseId" binding:"omitempty,uuid"`
	StoryID         *string `form:"storyId" binding:"omitempty,uuid"`
	ExamTestID      *string `form:"examTestId" binding:"omitempty,uuid"`
}

type CreateComment struct {
	LessonID        *string `json:"lessonId" binding:"omitempty,uuid"`
	VideoExerciseID *string `json:"videoExerciseId" binding:"omitempty,uuid"`
	StoryID         *string `json:"storyId" binding:"omitempty,uuid"`
	ExamTestID      *string `json:"examTestId" binding:"omitempty,uuid"`
	// ParentID makes this a reply. It must name a root comment; replying to
	// a reply is rejected by the service, which is where the one-level rule
	// lives (see CommentService.Create).
	ParentID *string `json:"parentId" binding:"omitempty,uuid"`
	Body     string  `json:"body" binding:"required,min=1,max=2000"`
}

type UpdateComment struct {
	Body string `json:"body" binding:"required,min=1,max=2000"`
}
