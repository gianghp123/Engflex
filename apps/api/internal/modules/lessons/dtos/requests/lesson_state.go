package requests

import "encoding/json"

// SaveAttemptCurrentActivity moves the resume pointer for one open lesson run.
type SaveAttemptCurrentActivity struct {
	CurrentActivityID string `json:"currentActivityId" binding:"required,uuid"`
}

// SaveActivityState replaces one activity's in-flight state. The raw body is
// validated against the activity type in the service.
type SaveActivityState struct {
	State json.RawMessage `json:"state" binding:"required" swaggertype:"object"`
}
