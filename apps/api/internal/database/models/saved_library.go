package models

import "time"

// SavedItem is a read-only projection of bookmarks and saved vocabulary.
type SavedItem struct {
	LessonID         *string `gorm:"type:uuid"`
	VideoExerciseID  *string `gorm:"type:uuid"`
	StoryID          *string `gorm:"type:uuid"`
	VocabularyItemID *string `gorm:"type:uuid"`
	Note             *string
	CreatedAt        time.Time
	Lesson           *Lesson         `gorm:"->;foreignKey:LessonID;references:ID"`
	VideoExercise    *VideoExercise  `gorm:"->;foreignKey:VideoExerciseID;references:ID"`
	Story            *Story          `gorm:"->;foreignKey:StoryID;references:ID"`
	VocabularyItem   *VocabularyItem `gorm:"->;foreignKey:VocabularyItemID;references:ID"`
}

func (SavedItem) TableName() string { return "saved_items" }

type SavedLibrary struct {
	Items     []*SavedItem `gorm:"-"`
	Total     int64
	WithNotes int64
	Vocab     int64
	Lesson    int64
	Video     int64
	Story     int64
}
