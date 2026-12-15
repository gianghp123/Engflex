package enums

// WordGameChapterType is the kind of target a word-game chapter drills.
type WordGameChapterType string

const (
	WordGameChapterTypeWord   WordGameChapterType = "word"
	WordGameChapterTypePhrase WordGameChapterType = "phrase"
	WordGameChapterTypeIdiom  WordGameChapterType = "idiom"
)
