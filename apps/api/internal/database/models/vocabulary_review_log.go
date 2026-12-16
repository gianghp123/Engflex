package models

import (
	"time"

	"engflex-api/internal/common/enums"
)

// VocabularyReviewLog is one grade event — the persisted go-fsrs ReviewLog.
// Retention stats, daily caps, and future per-user parameter training all read
// this table; rows are never rewritten.
type VocabularyReviewLog struct {
	ID     string `gorm:"type:uuid;primaryKey" json:"id"`
	UserID string `gorm:"type:text" json:"userId"`
	ItemID string `gorm:"type:uuid" json:"itemId"`
	// Grade is the learner's four-button answer for this review.
	Grade enums.ReviewGrade `gorm:"column:grade" json:"grade"`
	// StateBefore/StateAfter pin the lifecycle transition the grade caused.
	StateBefore enums.CardState `gorm:"column:state_before" json:"stateBefore"`
	StateAfter  enums.CardState `gorm:"column:state_after" json:"stateAfter"`
	Stability   float64         `gorm:"column:stability" json:"stability"`
	Difficulty  float64         `gorm:"column:difficulty" json:"difficulty"`
	// ScheduledDays is the interval the grade scheduled; ElapsedDays is the
	// interval the card had actually waited before this review.
	ScheduledDays int       `gorm:"column:scheduled_days" json:"scheduledDays"`
	ElapsedDays   int       `gorm:"column:elapsed_days" json:"elapsedDays"`
	ReviewedAt    time.Time `gorm:"column:reviewed_at" json:"reviewedAt"`
}

func (VocabularyReviewLog) TableName() string { return "vocabulary_review_logs" }
