package responses

import (
	"time"
)

type Bookmark struct {
	LessonID        *string   `json:"lessonId,omitempty"`
	VideoExerciseID *string   `json:"videoExerciseId,omitempty"`
	StoryID         *string   `json:"storyId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

type SavedLibrary struct {
	Items     []SavedItem `json:"items"`
	Total     int64       `json:"total"`
	WithNotes int64       `json:"withNotes"`
	Vocab     int64       `json:"vocab"`
	Lesson    int64       `json:"lesson"`
	Video     int64       `json:"video"`
	Story     int64       `json:"story"`
}

type SavedItem struct {
	LessonID         *string              `json:"lessonId,omitempty"`
	VideoExerciseID  *string              `json:"videoExerciseId,omitempty"`
	StoryID          *string              `json:"storyId,omitempty"`
	VocabularyItemID *string              `json:"vocabularyItemId,omitempty"`
	Note             *string              `json:"note,omitempty"`
	CreatedAt        time.Time            `json:"createdAt"`
	Lesson           *SavedLesson         `json:"lesson,omitempty"`
	VideoExercise    *SavedVideo          `json:"videoExercise,omitempty"`
	Story            *SavedStory          `json:"story,omitempty"`
	VocabularyItem   *SavedVocabularyItem `json:"vocabularyItem,omitempty"`
}

type SavedLesson struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
}

type SavedVideo struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type SavedStory struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Slug  string `json:"slug"`
}

type SavedVocabularyItem struct {
	ID         string `json:"id"`
	Term       string `json:"term"`
	Definition string `json:"definition"`
}
