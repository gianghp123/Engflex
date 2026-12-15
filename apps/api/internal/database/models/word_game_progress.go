package models

import "time"

// WordGameProgress is the per-user state for one chapter: the current run's
// counters (a run completes at 5 correct tries and stays frozen until the
// next attempt starts a fresh run) and the stored best (only ever ratchets
// up). Stars is the passed predicate: nil = not passed yet.
type WordGameProgress struct {
	UserID        string     `gorm:"column:user_id;type:text;primaryKey" json:"userId"`
	ChapterOrder  int        `gorm:"column:chapter_order;primaryKey" json:"chapterOrder"`
	RunAttempts   int        `gorm:"column:run_attempts;not null;default:0" json:"runAttempts"`
	RunCorrect    int        `gorm:"column:run_correct;not null;default:0" json:"runCorrect"`
	RunScoreSum   float64    `gorm:"column:run_score_sum;type:numeric(8,2);not null;default:0" json:"runScoreSum"`
	RunBestScore  float64    `gorm:"column:run_best_score;type:numeric(5,2);not null;default:0" json:"runBestScore"`
	Stars         *int       `gorm:"column:stars" json:"stars"`
	AvgScore      *float64   `gorm:"column:best_avg_score;type:numeric(5,2)" json:"avgScore"`
	BestScore     *float64   `gorm:"column:best_score;type:numeric(5,2)" json:"bestScore"`
	TotalAttempts int        `gorm:"column:total_attempts;not null;default:0" json:"attempts"`
	FirstPassedAt *time.Time `gorm:"column:first_passed_at" json:"firstPassedAt"`
	LastPassedAt  *time.Time `gorm:"column:last_passed_at" json:"lastPassedAt"`
	UpdatedAt     time.Time  `gorm:"autoUpdateTime" json:"updatedAt"`
}

func (WordGameProgress) TableName() string { return "word_game_progress" }
