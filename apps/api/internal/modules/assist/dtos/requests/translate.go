package requests

// Translate asks for one translation. Language is the target language as a
// BCP-47 code ("vi", "en", …). It is required here — unlike the explanation-
// language fragment embedded by other LLM requests — because a missing target
// has no sensible default for translation. Text's bound mirrors
// common.TranslateTextMaxLength (pinned by limits_test.go).
type Translate struct {
	Text     string `json:"text" binding:"required,max=280"`
	Language string `json:"language" binding:"required,max=16"`
}
