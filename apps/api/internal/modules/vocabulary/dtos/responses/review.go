package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

// ReviewCard is one queue entry: the word, its scheduling state, and the
// four candidate dues (one per grade button).
type ReviewCard struct {
	Item      *VocabularyItem      `json:"item"`
	UserState *UserVocabularyState `json:"userState"`
	// Previews keys are the ReviewGrade members ("again"|"hard"|"good"|"easy").
	Previews map[string]time.Time `json:"previews"`
}

// ReviewLimits mirrors the central user_settings row's review caps.
type ReviewLimits struct {
	NewPerDay     int `json:"newPerDay"`
	ReviewsPerDay int `json:"reviewsPerDay"`
}

// ReviewQueue is the session payload. DueNow may exceed len(Items): caps
// truncate what the session serves, never what the hub reports.
type ReviewQueue struct {
	Items  []ReviewCard `json:"items"`
	DueNow int          `json:"dueNow"`
	Limits ReviewLimits `json:"limits"`
}

// ReviewLog is one grade event, read-only (the inspector's history).
type ReviewLog struct {
	ID            string            `json:"id"`
	ItemID        string            `json:"itemId"`
	Grade         enums.ReviewGrade `json:"grade"`
	StateBefore   enums.CardState   `json:"stateBefore"`
	StateAfter    enums.CardState   `json:"stateAfter"`
	Stability     float64           `json:"stability"`
	Difficulty    float64           `json:"difficulty"`
	ScheduledDays int               `json:"scheduledDays"`
	ElapsedDays   int               `json:"elapsedDays"`
	ReviewedAt    time.Time         `json:"reviewedAt"`
}
