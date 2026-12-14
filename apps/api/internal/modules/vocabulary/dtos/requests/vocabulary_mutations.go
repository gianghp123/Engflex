package requests

import (
	"engflex-api/internal/common/enums"
	"engflex-api/internal/llm"
)

// CreateVocabularyDeck creates a flashcard deck (personal via
// /vocabulary-decks, or system-curated via the admin endpoint — the service
// method called decides which).
type CreateVocabularyDeck struct {
	CategoryID   *string `json:"categoryId" binding:"omitempty,uuid"`
	Name         string  `json:"name" binding:"required,max=200"`
	Description  string  `json:"description"`
	ThumbnailURL string  `json:"thumbnailUrl"`
	Level        string  `json:"level"`
}

// UpdateVocabularyDeck renames or re-categorises a deck.
type UpdateVocabularyDeck struct {
	CategoryID   *string              `json:"categoryId" binding:"omitempty,uuid"`
	Name         *string              `json:"name" binding:"omitempty,max=200"`
	Description  *string              `json:"description"`
	ThumbnailURL *string              `json:"thumbnailUrl"`
	Level        *string              `json:"level"`
	Status       *enums.PublishStatus `json:"status" binding:"omitempty,oneof=draft published"`
}

// CreateVocabularyDeckItem adds one flashcard row to a deck.
type CreateVocabularyDeckItem struct {
	DeckID            string  `json:"deckId" binding:"required,uuid"`
	VideoExerciseID   *string `json:"videoExerciseId" binding:"omitempty,uuid"`
	VideoTranscriptID *string `json:"videoTranscriptId" binding:"omitempty,uuid"`
	Phrase            string  `json:"phrase" binding:"required"`
	Meaning           string  `json:"meaning" binding:"required"`
	ExampleSentence   string  `json:"exampleSentence"`
	Note              string  `json:"note"`
}

// UpdateVocabularyDeckItem edits a flashcard row.
type UpdateVocabularyDeckItem struct {
	Phrase          *string `json:"phrase"`
	Meaning         *string `json:"meaning"`
	ExampleSentence *string `json:"exampleSentence"`
	Note            *string `json:"note"`
}

// CreateVocabularyItem adds a shared dictionary entry or a custom word.
type CreateVocabularyItem struct {
	Term         string                        `json:"term" binding:"required"`
	Definition   string                        `json:"definition"`
	CEFR         string                        `json:"cefr" binding:"required,oneof=A1 A2 B1 B2 C1 C2"`
	PartOfSpeech *enums.VocabularyPartOfSpeech `json:"partOfSpeech" binding:"omitempty,oneof=noun verb adjective adverb pronoun preposition conjunction interjection determiner phrase idiom phrasal_verb"`
	IPA          string                        `json:"ipa" binding:"max=400"`
}

// UpdateVocabularyItem edits a shared dictionary entry (admin-only, and
// only entries with no CreatedByUserID — a user's custom word stays theirs
// to manage, this never touches it).
type UpdateVocabularyItem struct {
	Term         *string                       `json:"term"`
	Definition   *string                       `json:"definition"`
	CEFR         *string                       `json:"cefr" binding:"omitempty,oneof=A1 A2 B1 B2 C1 C2"`
	PartOfSpeech *enums.VocabularyPartOfSpeech `json:"partOfSpeech" binding:"omitempty,oneof=noun verb adjective adverb pronoun preposition conjunction interjection determiner phrase idiom phrasal_verb"`
	Status       *enums.PublishStatus          `json:"status" binding:"omitempty,oneof=draft published"`
	IPA          *string                       `json:"ipa" binding:"omitempty,max=400"`
}

// SaveUserVocabulary saves per-user state over a shared item (idempotent).
type SaveUserVocabulary struct {
	ItemID          string  `json:"itemId" binding:"required,uuid"`
	SourceType      string  `json:"sourceType" binding:"required,oneof=lesson conversation video manual story"`
	SourceID        *string `json:"sourceId" binding:"omitempty,uuid"`
	Note            *string `json:"note"`
	EncounteredForm *string `json:"encounteredForm" binding:"omitempty,max=255"`
	Mastered        *bool   `json:"mastered"`
}

// AddUserVocabularyWord adds a word by content: find-or-create the visible
// entry (the caller's own first, then the published curated one), then enrol
// it. Idempotent — re-adding a saved word never rewrites note, source,
// mastery, or the SRS schedule.
type AddUserVocabularyWord struct {
	Term         string             `json:"term" binding:"required,max=255"`
	Definition   string             `json:"definition" binding:"max=1000"`
	CEFR         string             `json:"cefr" binding:"required,oneof=A1 A2 B1 B2 C1 C2"`
	PartOfSpeech *string            `json:"partOfSpeech" binding:"omitempty,oneof=noun verb adjective adverb pronoun preposition conjunction interjection determiner phrase idiom phrasal_verb"`
	Context      string             `json:"context" binding:"max=280"`
	Details      *VocabularyDetails `json:"details"`
	SourceType   string             `json:"sourceType" binding:"omitempty,oneof=lesson conversation video manual story"`
	SourceID     *string            `json:"sourceId" binding:"omitempty,uuid"`
}

// VocabularyDetails is the request-side wire copy of the response shape — tygo
// cannot resolve cross-package types, so the fields are repeated verbatim.
// The barrel resolves the duplicate TS name in favour of the response copy;
// structural typing keeps them assignable.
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

type VocabularyContext struct {
	Label string `json:"label"`
	Quote string `json:"quote"`
}

type Collocation struct {
	Phrase  string `json:"phrase"`
	Pattern string `json:"pattern"`
	Example string `json:"example"`
}

type WordForm struct {
	FormType string   `json:"formType"`
	Forms    []string `json:"forms"`
}

// GenerateWordDraft asks for an LLM-authored word draft for the add-word
// dialog. Read-only: nothing is stored; the reviewed result rides
// POST /user-vocabulary/words.
type GenerateWordDraft struct {
	llm.LanguageParam `tstype:",extends"`
	Term              string `json:"term" binding:"required,max=255"`
	Context           string `json:"context" binding:"max=400"`
}
