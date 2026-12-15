package models

import "time"

// WordGameChapterExample is one example sentence under a word-game chapter.
type WordGameChapterExample struct {
	ID        string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	ChapterID string    `gorm:"column:chapter_id;type:uuid;not null" json:"chapterId"`
	Ordinal   int       `gorm:"not null" json:"ordinal"`
	Text      string    `gorm:"not null" json:"text"`
	AudioKey  string    `gorm:"column:audio_key;not null;default:''" json:"audioKey"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (WordGameChapterExample) TableName() string { return "word_game_chapter_examples" }
