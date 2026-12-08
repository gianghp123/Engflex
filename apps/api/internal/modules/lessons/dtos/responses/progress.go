package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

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

// WritingProgress is the owner-only stored prose for one writing part, so a
// reload can prefill the editor without asking the learner to retype.
type WritingProgress struct {
	Text     string `json:"text"`
	Language string `json:"language"`
	Redacted bool   `json:"redacted"`
}

// AttemptProgress is the resume payload: run state, per-activity graded
// questions keyed by activity id (checkable activities only), the ids of
// every part with a recorded result — writing and speaking included — and
// the stored writing prose for an open run.
type AttemptProgress struct {
	Attempt AttemptSummary `json:"attempt"`
	// Checks carries graded questions for checkable activities only.
	Checks map[string][]CheckedQuestion `json:"checks"`
	// CompletedParts lists the activity ids present in the run's result map:
	// the server's own finalize rule (any recorded entry covers a part).
	CompletedParts []string `json:"completedParts"`
	// Writing carries stored prose keyed by writing activity id; omitted when
	// the run has no writing part. Redacted text is empty and must not be
	// resurrected.
	Writing map[string]WritingProgress `json:"writing,omitempty"`
	// CurrentActivityID is the resume pointer for the open run.
	CurrentActivityID string `json:"currentActivityId,omitempty"`
	// CurrentPartNumber is the part number of the resume pointer's activity.
	CurrentPartNumber int `json:"currentPartNumber,omitempty"`
	// ActivityStates carries the in-flight state documents keyed by activity
	// id. Presence never marks the part complete.
	ActivityStates map[string]ActivityState `json:"activityStates"`
	// Speaking carries per-item pronunciation results keyed by speaking
	// activity id, so a reload can render scored items without re-scoring.
	Speaking map[string]SpeakingPartState `json:"speaking"`
}

// ActivityState is the in-flight state of one activity. Fields are optional
// by type: questionIndex/answers for checkable parts, draft for writing,
// itemIndex for speaking.
type ActivityState struct {
	QuestionIndex *int              `json:"questionIndex,omitempty"`
	Answers       map[string]string `json:"answers,omitempty"`
	Draft         *string           `json:"draft,omitempty"`
	ItemIndex     *int              `json:"itemIndex,omitempty"`
}

// SpeakingItemState is one scored read-aloud item rehydrated for resume.
type SpeakingItemState struct {
	Index  int                  `json:"index"`
	Result *PronunciationResult `json:"result,omitempty"`
}

// SpeakingPartState carries every scored item of one speaking part, in item
// order.
type SpeakingPartState struct {
	Items []SpeakingItemState `json:"items"`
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
	AttemptID   string              `json:"attemptId"`
	Status      enums.AttemptStatus `json:"status"`
	Score       *float64            `json:"score"`
	Parts       []LessonPartSummary `json:"parts"`
	CreatedAt   time.Time           `json:"createdAt"`
	CompletedAt *time.Time          `json:"completedAt"`
}

type LessonAttemptRun struct {
	AttemptID            string              `json:"attemptId"`
	Status               enums.AttemptStatus `json:"status"`
	Score                *float64            `json:"score"`
	CurrentActivityID    string              `json:"currentActivityId,omitempty"`
	CurrentPartNumber    int                 `json:"currentPartNumber,omitempty"`
	PartsCompleted       int                 `json:"partsCompleted"`
	PartsTotal           int                 `json:"partsTotal"`
	CompletedActivityIDs []string            `json:"completedActivityIds"`
	CreatedAt            time.Time           `json:"createdAt"`
	CompletedAt          *time.Time          `json:"completedAt"`
	DurationSec          *int                `json:"durationSec"`
}

type LessonAttemptHistory struct {
	Open      *LessonAttemptRun  `json:"open,omitempty"`
	Completed []LessonAttemptRun `json:"completed"`
}
