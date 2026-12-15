package pronunciation

import "sync"

// InflightGuard caps concurrent pronunciation scores per user. One guard is
// shared by every module that calls the shared Scorer (lessons and the word
// game) so a user never has two scoring uploads in flight at once.
type InflightGuard struct {
	mu  sync.Mutex
	max int
	now map[string]int
}

func NewInflightGuard(max int) *InflightGuard {
	return &InflightGuard{max: max, now: map[string]int{}}
}

func (g *InflightGuard) Acquire(userID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.now[userID] >= g.max {
		return false
	}
	g.now[userID]++
	return true
}

func (g *InflightGuard) Release(userID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.now[userID] > 0 {
		g.now[userID]--
	}
}
