package models

import (
	"time"

	"engflex-api/internal/common/enums"
)

// UserVocabulary is the per-user state over a shared vocabulary item:
// where it came from, the personal note, and the FSRS scheduling state
// (indexed for the due queue).
type UserVocabulary struct {
	UserID string `gorm:"type:text;primaryKey" json:"userId"`
	ItemID string `gorm:"type:uuid;primaryKey" json:"itemId"`
	// Item is the shared dictionary entry behind ItemID. "->" keeps it out
	// of GORM's write path: a state row read back with the item attached must
	// never save the item again on update.
	Item       *VocabularyItem        `gorm:"->;foreignKey:ItemID;references:ID" json:"item,omitempty"`
	SourceType enums.VocabularySource `gorm:"column:source_type;not null" json:"sourceType"`
	SourceID   *string                `gorm:"type:uuid" json:"sourceId"`
	Note       *string                `json:"note"`
	// EncounteredForm is the inflected surface the learner saved ("ran" for
	// run). It never changes the enrolled headword; it only lets the saved
	// card show the form they actually met.
	EncounteredForm *string `gorm:"column:encountered_form" json:"encounteredForm"`
	// FSRS scheduling state. State/Stability/Difficulty/Reps/Lapses mirror the
	// go-fsrs Card; SRSDueAt is the card's Due, maintained by every review —
	// the review loop owns these fields, Save only preserves them.
	State      enums.CardState `gorm:"column:state;not null;default:'new'" json:"state"`
	Stability  float64         `gorm:"column:stability;not null;default:0" json:"stability"`
	Difficulty float64         `gorm:"column:difficulty;not null;default:0" json:"difficulty"`
	Reps       int             `gorm:"column:reps;not null;default:0" json:"reps"`
	Lapses     int             `gorm:"column:lapses;not null;default:0" json:"lapses"`
	// RemainingSteps round-trips go-fsrs's learning-step position; without it
	// a reloaded Learning card loses its in-session sub-steps entirely.
	RemainingSteps int        `gorm:"column:remaining_steps;not null;default:0" json:"remainingSteps"`
	SRSDueAt       *time.Time `gorm:"column:srs_due_at" json:"srsDueAt"`
	LastReviewedAt *time.Time `gorm:"column:last_reviewed_at" json:"lastReviewedAt"`
	CreatedAt      time.Time  `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (UserVocabulary) TableName() string { return "user_vocabulary" }
