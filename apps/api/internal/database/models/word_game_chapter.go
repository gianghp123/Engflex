package models

import (
	"time"

	"engflex-api/internal/common/enums"
)

// WordGameChapter is one seeded pronunciation target in the word-game path.
// Content is read-only seed data: ord is the global chapter order, world
// groups 75 chapters (world 1 = ord 1..75). Examples is a read-only relation
// filled by the repository (second constant query grouped in Go).
type WordGameChapter struct {
	ID            string                    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Ord           int                       `gorm:"column:ord;not null;uniqueIndex" json:"order"`
	World         int                       `gorm:"not null" json:"world"`
	Text          string                    `gorm:"not null" json:"text"`
	Type          enums.WordGameChapterType `gorm:"column:type;not null" json:"type"`
	Ipa           string                    `gorm:"column:ipa;not null;default:''" json:"ipa"`
	Meaning       string                    `gorm:"not null;default:''" json:"meaning"`
	FrequencyRank int                       `gorm:"column:frequency_rank;not null;default:0" json:"frequencyRank"`
	Difficulty    float64                   `gorm:"type:numeric(6,3);not null;default:0" json:"difficulty"`
	WordAudioKey  string                    `gorm:"column:word_audio_key;not null;default:''" json:"wordAudioKey"`
	Examples      []*WordGameChapterExample `gorm:"->;foreignKey:ChapterID;references:ID" json:"examples,omitempty"`
	CreatedAt     time.Time                 `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt     time.Time                 `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (WordGameChapter) TableName() string { return "word_game_chapters" }
