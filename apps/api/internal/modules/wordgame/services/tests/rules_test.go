package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/wordgame/services"
)

func TestIsCorrect(t *testing.T) {
	tests := []struct {
		name  string
		score float64
		want  bool
	}{
		{name: "below threshold is a miss", score: 59.99, want: false},
		{name: "threshold itself is correct", score: 60.0, want: true},
		{name: "high score is correct", score: 95.5, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, services.IsCorrect(tt.score))
		})
	}
}

func TestStarsFor(t *testing.T) {
	tests := []struct {
		name     string
		avg      float64
		attempts int
		want     int
	}{
		{name: "three stars at both bounds", avg: 85, attempts: 7, want: 3},
		{name: "three stars needs attempt cap", avg: 85, attempts: 8, want: 2},
		{name: "three stars needs avg floor", avg: 84.9, attempts: 7, want: 2},
		{name: "two stars at both bounds", avg: 65, attempts: 12, want: 2},
		{name: "two stars needs attempt cap", avg: 65, attempts: 13, want: 1},
		{name: "two stars needs avg floor", avg: 64.9, attempts: 12, want: 1},
		{name: "one star otherwise", avg: 100, attempts: 50, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, services.StarsFor(tt.avg, tt.attempts))
		})
	}
}

func TestIsUnlocked(t *testing.T) {
	tests := []struct {
		name           string
		order          int
		previousPassed bool
		selfPassed     bool
		want           bool
	}{
		{name: "chapter 1 is always open", order: 1, previousPassed: false, selfPassed: false, want: true},
		{name: "previous passed unlocks next", order: 2, previousPassed: true, selfPassed: false, want: true},
		{name: "locked until previous passes", order: 2, previousPassed: false, selfPassed: false, want: false},
		{name: "passed chapter stays replayable", order: 5, previousPassed: false, selfPassed: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, services.IsUnlocked(tt.order, tt.previousPassed, tt.selfPassed))
		})
	}
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }

func TestApplyAttempt(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name                string
		initial             *models.WordGameProgress
		scores              []float64
		wantStars           int
		wantAvg             float64
		wantBest            float64
		wantRunAttempts     int
		wantRunCorrect      int
		wantTotalAttempts   int
		wantRunResultAtLast bool
		wantRunStars        int
		wantRunAvg          float64
		wantRunBest         float64
		wantRunTries        int
		wantNewBestLast     bool
	}{
		{
			name:      "accumulates non-consecutive correct tries until five",
			scores:    []float64{90, 40, 80, 70, 60, 75},
			wantStars: 2, wantAvg: 75, wantBest: 90,
			wantRunAttempts: 6, wantRunCorrect: 5, wantTotalAttempts: 6,
			wantRunResultAtLast: true, wantRunStars: 2, wantRunAvg: 75, wantRunBest: 90, wantRunTries: 6,
			wantNewBestLast: true,
		},
		{
			name:      "four correct tries is not passed yet",
			scores:    []float64{59.9, 80, 80, 80, 80},
			wantStars: 0, wantAvg: 0, wantBest: 0,
			wantRunAttempts: 5, wantRunCorrect: 4, wantTotalAttempts: 5,
			wantRunResultAtLast: false,
		},
		{
			name:      "three stars when avg>=85 and attempts<=7",
			scores:    []float64{90, 40, 90, 90, 90, 95},
			wantStars: 3, wantAvg: 91, wantBest: 95,
			wantRunAttempts: 6, wantRunCorrect: 5, wantTotalAttempts: 6,
			wantRunResultAtLast: true, wantRunStars: 3, wantRunAvg: 91, wantRunBest: 95, wantRunTries: 6,
			wantNewBestLast: true,
		},
		{
			name:      "one star when attempts exceed twelve",
			scores:    []float64{30, 30, 30, 30, 30, 30, 30, 30, 70, 70, 70, 70, 70},
			wantStars: 1, wantAvg: 70, wantBest: 70,
			wantRunAttempts: 13, wantRunCorrect: 5, wantTotalAttempts: 13,
			wantRunResultAtLast: true, wantRunStars: 1, wantRunAvg: 70, wantRunBest: 70, wantRunTries: 13,
			wantNewBestLast: true,
		},
		{
			name:      "score exactly at threshold counts as correct",
			scores:    []float64{60, 60, 60, 60, 60},
			wantStars: 1, wantAvg: 60, wantBest: 60,
			wantRunAttempts: 5, wantRunCorrect: 5, wantTotalAttempts: 5,
			wantRunResultAtLast: true, wantRunStars: 1, wantRunAvg: 60, wantRunBest: 60, wantRunTries: 5,
			wantNewBestLast: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.initial
			if p == nil {
				p = &models.WordGameProgress{UserID: "user_1", ChapterOrder: 4}
			}
			var last *services.RunResult
			var lastNewBest bool
			for index, score := range tt.scores {
				last, lastNewBest = services.ApplyAttempt(p, score, t0.Add(time.Duration(index)*time.Second))
			}
			assert.Equal(t, tt.wantRunAttempts, p.RunAttempts)
			assert.Equal(t, tt.wantRunCorrect, p.RunCorrect)
			assert.Equal(t, tt.wantTotalAttempts, p.TotalAttempts)
			assert.Equal(t, tt.wantRunResultAtLast, last != nil)
			if tt.wantStars == 0 {
				assert.Nil(t, p.Stars)
			} else {
				require.NotNil(t, p.Stars)
				assert.Equal(t, tt.wantStars, *p.Stars)
			}
			if tt.wantAvg > 0 {
				require.NotNil(t, p.AvgScore)
				assert.Equal(t, tt.wantAvg, *p.AvgScore)
				require.NotNil(t, p.BestScore)
				assert.Equal(t, tt.wantBest, *p.BestScore)
				require.NotNil(t, p.FirstPassedAt)
				require.NotNil(t, p.LastPassedAt)
			}
			if tt.wantRunResultAtLast {
				require.NotNil(t, last)
				assert.Equal(t, tt.wantRunStars, last.Stars)
				assert.Equal(t, tt.wantRunAvg, last.AvgScore)
				assert.Equal(t, tt.wantRunBest, last.BestScore)
				assert.Equal(t, tt.wantRunTries, last.Attempts)
				assert.Equal(t, tt.wantNewBestLast, lastNewBest)
			}
		})
	}
}

func TestApplyAttemptReplayKeepsBest(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	p := &models.WordGameProgress{
		UserID: "user_1", ChapterOrder: 4,
		RunAttempts: 6, RunCorrect: 5, RunScoreSum: 455, RunBestScore: 95,
		Stars: intPtr(3), AvgScore: floatPtr(90), BestScore: floatPtr(95),
		TotalAttempts: 6, FirstPassedAt: &t0, LastPassedAt: &t0,
	}
	// First attempt after a pass starts a new run.
	res, newBest := services.ApplyAttempt(p, 50, t1)
	assert.Nil(t, res)
	assert.False(t, newBest)
	assert.Equal(t, 1, p.RunAttempts)
	assert.Equal(t, 0, p.RunCorrect)
	assert.Equal(t, 7, p.TotalAttempts)
	assert.Equal(t, 3, *p.Stars)
	assert.Equal(t, 90.0, *p.AvgScore)
	assert.Equal(t, 95.0, *p.BestScore)
	assert.True(t, p.FirstPassedAt.Equal(t0))
	assert.True(t, p.LastPassedAt.Equal(t0))

	// Five correct tries at 80 complete a 2-star, 80-avg run: best stays 3/90/95.
	for i := 0; i < 5; i++ {
		res, newBest = services.ApplyAttempt(p, 80, t1.Add(time.Duration(i+1)*time.Minute))
	}
	require.NotNil(t, res)
	assert.Equal(t, 2, res.Stars)
	assert.Equal(t, 80.0, res.AvgScore)
	assert.Equal(t, 80.0, res.BestScore)
	assert.Equal(t, 6, res.Attempts, "the miss before the five correct tries counts toward the run")
	assert.False(t, newBest)
	assert.Equal(t, 3, *p.Stars)
	assert.Equal(t, 90.0, *p.AvgScore)
	assert.Equal(t, 95.0, *p.BestScore)
	assert.Equal(t, 12, p.TotalAttempts)
	assert.True(t, p.FirstPassedAt.Equal(t0))
	assert.True(t, p.LastPassedAt.After(t0))

	// A better run (avg 96) ratchets the best up.
	// (next attempt starts a fresh run because the previous run is frozen)
	for i := 0; i < 5; i++ {
		res, newBest = services.ApplyAttempt(p, 96, t1.Add(time.Duration(i+10)*time.Minute))
	}
	require.NotNil(t, res)
	assert.True(t, newBest)
	assert.Equal(t, 3, *p.Stars)
	assert.Equal(t, 96.0, *p.AvgScore)
	assert.Equal(t, 96.0, *p.BestScore)
}
