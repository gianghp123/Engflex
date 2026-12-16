package responses

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// Persona is an AI partner row (name feeds turn display names). Usage is
// set only for an admin caller — the delete-impact block, same convention
// as responses.LessonDetail.Usage.
type Persona struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	RoleTitle   string             `json:"roleTitle"`
	Personality string             `json:"personality"`
	Style       string             `json:"style"`
	Objective   string             `json:"objective"`
	Gender      enums.Gender       `json:"gender"`
	DefaultCEFR *enums.CEFR        `json:"defaultCefr"`
	Usage       []common.UsageItem `json:"usage,omitempty"`
}
