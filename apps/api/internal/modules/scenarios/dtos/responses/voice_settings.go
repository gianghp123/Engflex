package responses

import "time"

// VoiceSettings is the admin GET/PUT response. It deliberately omits the
// singleton id: the resource is the row.
type VoiceSettings struct {
	FreeTalkMaxDurationMin int       `json:"freeTalkMaxDurationMin"`
	UpdatedAt              time.Time `json:"updatedAt"`
	UpdatedBy              string    `json:"updatedBy"`
}
