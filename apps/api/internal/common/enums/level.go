package enums

// Level is the onboarding proficiency bucket
// (user_profiles.preferences.level).
type Level string

const (
	LevelBeginner     Level = "beginner"
	LevelIntermediate Level = "intermediate"
	LevelAdvanced     Level = "advanced"
)

// CEFR maps the onboarding bucket to the CEFR code the voice engine expects.
// beginner -> A2, intermediate -> B1, advanced -> C1. Empty level -> "" so the
// engine falls back to the scenario CEFR / B1.
func (l Level) CEFR() string {
	switch l {
	case LevelBeginner:
		return "A2"
	case LevelIntermediate:
		return "B1"
	case LevelAdvanced:
		return "C1"
	default:
		return ""
	}
}
