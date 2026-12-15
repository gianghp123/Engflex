package services

import (
	"time"

	"engflex-api/internal/database/models"
)

// Game policy. CorrectScoreThreshold=60 comes from the D11 benchmark
// threshold sweep (spec §1): human>=8 pass 93%, human<=5 pass 13% at 60.
const (
	CorrectScoreThreshold = 60.0
	RequiredCorrect       = 5
)

// StarRule is one star tier; both conditions must hold (engclaw's rules).
type StarRule struct {
	MinAvg      float64
	MaxAttempts int
}

var (
	ThreeStarRule = StarRule{MinAvg: 85, MaxAttempts: 7}
	TwoStarRule   = StarRule{MinAvg: 65, MaxAttempts: 12}
)

// RunResult is what one completed run earned.
type RunResult struct {
	Stars     int
	AvgScore  float64
	BestScore float64
	Attempts  int
}

func IsCorrect(score float64) bool { return score >= CorrectScoreThreshold }

func StarsFor(avgScore float64, attempts int) int {
	if avgScore >= ThreeStarRule.MinAvg && attempts <= ThreeStarRule.MaxAttempts {
		return 3
	}
	if avgScore >= TwoStarRule.MinAvg && attempts <= TwoStarRule.MaxAttempts {
		return 2
	}
	return 1
}

// IsUnlocked: chapter 1 is always open; otherwise the previous chapter must be
// passed (or this chapter itself is already passed, so replays stay reachable).
func IsUnlocked(order int, previousPassed, selfPassed bool) bool {
	return order <= 1 || previousPassed || selfPassed
}

// ApplyAttempt records one scored attempt on p and returns the completed run's
// result (nil unless this attempt completed the run) plus whether the stored
// best improved. The next attempt after a pass starts a new run (counters
// reset) while the stored best only ever ratchets up.
func ApplyAttempt(p *models.WordGameProgress, score float64, now time.Time) (*RunResult, bool) {
	if p.Stars != nil && p.RunCorrect >= RequiredCorrect {
		p.RunAttempts = 0
		p.RunCorrect = 0
		p.RunScoreSum = 0
		p.RunBestScore = 0
	}
	p.RunAttempts++
	p.TotalAttempts++
	if IsCorrect(score) {
		p.RunCorrect++
		p.RunScoreSum += score
		if score > p.RunBestScore {
			p.RunBestScore = score
		}
	}
	if p.RunCorrect < RequiredCorrect {
		return nil, false
	}
	avg := p.RunScoreSum / float64(RequiredCorrect)
	run := &RunResult{
		Stars:     StarsFor(avg, p.RunAttempts),
		AvgScore:  avg,
		BestScore: p.RunBestScore,
		Attempts:  p.RunAttempts,
	}
	prevStars := 0
	if p.Stars != nil {
		prevStars = *p.Stars
	}
	prevAvg := 0.0
	if p.AvgScore != nil {
		prevAvg = *p.AvgScore
	}
	newBest := p.Stars == nil || run.Stars > prevStars || run.AvgScore > prevAvg
	stars := run.Stars
	if p.Stars != nil && *p.Stars > stars {
		stars = *p.Stars
	}
	p.Stars = &stars
	avgBest := run.AvgScore
	if p.AvgScore != nil && *p.AvgScore > avgBest {
		avgBest = *p.AvgScore
	}
	p.AvgScore = &avgBest
	best := run.BestScore
	if p.BestScore != nil && *p.BestScore > best {
		best = *p.BestScore
	}
	p.BestScore = &best
	if p.FirstPassedAt == nil {
		first := now
		p.FirstPassedAt = &first
	}
	last := now
	p.LastPassedAt = &last
	p.UpdatedAt = now
	return run, newBest
}
