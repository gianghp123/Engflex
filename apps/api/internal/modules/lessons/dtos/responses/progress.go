package responses

import "engflex-api/internal/common/enums"

// CheckedQuestion is one already-graded question, rehydrated for resume: the
// learner's pick plus the reveal (correct key + explanation) the check
// unlocked. Only ever served for the attempt owner's open run.
type CheckedQuestion struct {
	Index       int    `json:"index"`
	Key         string `json:"key"`
	Correct     bool   `json:"correct"`
	CorrectKey  string `json:"correctKey"`
	Explanation string `json:"explanation"`
}

// AttemptProgress is the resume payload: run state, per-activity graded
// questions keyed by activity id (checkable activities only), and the ids of
// every part with a recorded result — writing and speaking included.
type AttemptProgress struct {
	Attempt AttemptSummary `json:"attempt"`
	// Checks carries graded questions for checkable activities only.
	Checks map[string][]CheckedQuestion `json:"checks"`
	// CompletedParts lists the activity ids present in the run's result map:
	// the server's own finalize rule (any recorded entry covers a part).
	CompletedParts []string `json:"completedParts"`
}

// LessonProgressSummary is one lesson's hub progress: the representative
// attempt's status and the ids of its attached parts (any activity type).
type LessonProgressSummary struct {
	LessonID             string              `json:"lessonId"`
	Status               enums.AttemptStatus `json:"status"`
	CompletedActivityIDs []string            `json:"completedActivityIds"`
}

// LessonPartSummary is one part of a finished lesson run: the activity's
// identity for rendering plus the score the server stored for that part.
type LessonPartSummary struct {
	ActivityID string             `json:"activityId"`
	PartNumber int                `json:"partNumber"`
	Type       enums.ActivityType `json:"type"`
	Title      string             `json:"title"`
	Score      float64            `json:"score"`
	// Status is scored / skipped / ai_unavailable — a failed AI part must not
	// read as a deliberate zero.
	Status string `json:"status"`
}

// LessonRunSummary is the post-lesson recap: the completed attempt's overall
// score (the mean of its parts) plus every attached part in lesson order.
type LessonRunSummary struct {
	AttemptID string              `json:"attemptId"`
	Score     *float64            `json:"score"`
	Parts     []LessonPartSummary `json:"parts"`
}
