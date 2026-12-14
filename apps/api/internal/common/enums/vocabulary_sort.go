package enums

// VocabularySort is the API-only list sort order for the vocabulary hub.
// Mastery was removed with the manual mastered flag — interval (soonest due
// first) is the schedule-aware replacement.
type VocabularySort string

const (
	VocabularySortRecent   VocabularySort = "recent"
	VocabularySortAlpha    VocabularySort = "alphabetical"
	VocabularySortInterval VocabularySort = "interval"
)

