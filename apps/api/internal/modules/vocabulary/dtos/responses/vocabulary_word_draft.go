package responses

// WordDraft sources reported to the dialog: a usable dictionary entry wins
// without an engine call; "llm" is the generated fallback.
const (
	WordDraftSourceDictionary = "dictionary"
	WordDraftSourceLLM        = "llm"
)

// WordDraft is the generated draft the add-word dialog fills itself with.
// Details is the same wire shape as a saved item's details, minus audio — an
// LLM cannot produce audio, so those fields stay empty. Source tells the
// dialog whether the fields came from the shared dictionary (read-only,
// enroll the existing item) or the model (editable custom word).
type WordDraft struct {
	Definition   string            `json:"definition"`
	CEFR         string            `json:"cefr"`
	PartOfSpeech string            `json:"partOfSpeech"`
	Details      VocabularyDetails `json:"details"`
	Source       string            `json:"source"`
	// ItemID is the visible dictionary entry a dictionary draft came from;
	// empty for an LLM draft. The dialog enrolls this item on save.
	ItemID string `json:"itemId,omitempty"`
	// MatchedForm is the inflected surface that resolved to the base entry
	// (e.g. "running" → run), passed through as the saved card's encountered form.
	MatchedForm string `json:"matchedForm,omitempty"`
}
