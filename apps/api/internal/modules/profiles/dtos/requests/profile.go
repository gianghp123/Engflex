package requests

import "engflex-api/internal/common/enums"

// UpdateProfile carries the onboarding/profile preference fields
// (all optional; partial update).
type UpdateProfile struct {
	Level              enums.Level           `json:"level" binding:"omitempty,oneof=beginner intermediate advanced"`
	Goals              []enums.Goal          `json:"goals" binding:"omitempty,min=1"`
	DailyCommitmentMin int                   `json:"dailyCommitmentMin" binding:"omitempty,oneof=5 10 15 30"`
	Topics             []enums.InterestTopic `json:"topics" binding:"omitempty,min=2"`
}

// UpdateUserSettings edits the central per-user app settings row. Bounds
// mirror the user_settings CHECK constraints, guarded by common constants
// (limits_test.go). Required fields: the settings are always sent whole.
type UpdateUserSettings struct {
	NewPerDay        int     `json:"newPerDay" binding:"required,min=5,max=100"`
	ReviewsPerDay    int     `json:"reviewsPerDay" binding:"required,min=10,max=500"`
	RequestRetention float64 `json:"requestRetention" binding:"required,min=0.70,max=0.99"`
	MaximumInterval  int     `json:"maximumInterval" binding:"required,min=1,max=36500"`
}
