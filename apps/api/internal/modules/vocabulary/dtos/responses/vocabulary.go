package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

// VocabularyContext is one labeled usage quote ("Webhook delivery...").
type VocabularyContext struct {
	Label string `json:"label"`
	Quote string `json:"quote"`
}

// Collocation is a fixed phrase with its pattern ("adv + adj").
type Collocation struct {
	Phrase  string `json:"phrase"`
	Pattern string `json:"pattern"`
	Example string `json:"example"`
}

// WordForm is one morphology entry (noun/adverb/antonym forms).
type WordForm struct {
	FormType string   `json:"formType"`
	Forms    []string `json:"forms"`
}

// VocabularyDetails mirrors vocabulary_items.details (jsonb): everything the
// word-detail screen renders beyond the core columns.
type VocabularyDetails struct {
	IPA              string              `json:"ipa"`
	AudioUS          string              `json:"audioUs"`
	AudioUK          string              `json:"audioUk"`
	Syllables        string              `json:"syllables"`
	StressTip        string              `json:"stressTip"`
	CommonSlip       string              `json:"commonSlip"`
	LongDefinition   string              `json:"longDefinition"`
	LongDefinitionVI string              `json:"longDefinitionVi,omitempty"`
	Etymology        string              `json:"etymology"`
	Contexts         []VocabularyContext `json:"contexts"`
	Collocations     []Collocation       `json:"collocations"`
	WordForms        []WordForm          `json:"wordForms"`
	Pronunciations   []string            `json:"pronunciations,omitempty"`
	Synonyms         []string            `json:"synonyms,omitempty"`
	Antonyms         []string            `json:"antonyms,omitempty"`
	Stub             bool                `json:"stub,omitempty"`
}

// UserVocabularyState is the user's row over a shared item. ItemID is the
// shared item (needed to correlate, display, and DELETE the row). The FSRS
// fields are the scheduling state the review loop owns; mature is derived
// from them (state = review with a ≥21-day interval), never stored.
type UserVocabularyState struct {
	// Item is the shared dictionary entry behind ItemID, joined server-side so
	// the hub does not refetch the catalog and re-join by id.
	Item       *VocabularyItem        `json:"item,omitempty"`
	ItemID     string                 `json:"itemId"`
	SourceType enums.VocabularySource `json:"sourceType"`
	SourceID   *string                `json:"sourceId"`
	Note       *string                `json:"note"`
	// EncounteredForm is the surface form the learner saved ("ran" for run);
	// the enrolled headword remains Item.Term.
	EncounteredForm *string         `json:"encounteredForm"`
	State           enums.CardState `json:"state"`
	Stability       float64         `json:"stability"`
	Difficulty      float64         `json:"difficulty"`
	Reps            int             `json:"reps"`
	Lapses          int             `json:"lapses"`
	SRSDueAt        *time.Time      `json:"srsDueAt"`
	LastReviewedAt  *time.Time      `json:"lastReviewedAt"`
	CreatedAt       time.Time       `json:"createdAt"`
}

// VocabularyItem is a vocabulary hub card / word detail payload.
type VocabularyItem struct {
	ID           string                        `json:"id"`
	Term         string                        `json:"term"`
	PartOfSpeech *enums.VocabularyPartOfSpeech `json:"partOfSpeech"`
	CEFR         *enums.CEFR                   `json:"cefr"`
	Definition   string                        `json:"definition"`
	DefinitionVI string                        `json:"definitionVi"`
	Status       enums.PublishStatus           `json:"status"`
	Details      *VocabularyDetails            `json:"details"`
	UserState    *UserVocabularyState          `json:"userState"`
}

// VocabularyLookup is the dock's dictionary answer. Item is omitted when the
// term is not in the dictionary; Personal labels the caller's own entry.
// MatchedForm is set only when an inflected surface form resolved to a base
// headword ("running" → run), so the UI can say "from running"; FormType
// labels that surface ("present participle") for a form-of card.
type VocabularyLookup struct {
	Item        *VocabularyItem `json:"item,omitempty"`
	Personal    bool            `json:"personal"`
	Saved       bool            `json:"saved"`
	MatchedForm string          `json:"matchedForm,omitempty"`
	FormType    string          `json:"formType,omitempty"`
}

// VocabularyItemAudio is the cached audio key returned after on-demand TTS.
type VocabularyItemAudio struct {
	AudioUS string `json:"audioUs"`
}

// VocabularyIPA is the dictionary provider's answer for a term. An empty IPA
// is a normal answer (a phrase or a sparse entry), not an error.
type VocabularyIPA struct {
	IPA string `json:"ipa"`
}

// VocabularyStats aggregates the hub's four stat cards (computed by
// services from user_vocabulary).
type VocabularyStats struct {
	TotalSaved      int `json:"totalSaved"`
	Mastered        int `json:"mastered"`
	NeedsReview     int `json:"needsReview"`
	CustomAdditions int `json:"customAdditions"`
	DueToday        int `json:"dueToday"`
	RetentionPct    int `json:"retentionPct"`
}
