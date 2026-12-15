package tests

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/voice/pronunciation"
)

func TestInflightGuard(t *testing.T) {
	tests := []struct {
		name    string
		max     int
		first   string
		second  string
		wantTwo bool
	}{
		{name: "single slot blocks a second entry for the same user", max: 1, first: "user_1", second: "user_1", wantTwo: false},
		{name: "single slot allows another user", max: 1, first: "user_1", second: "user_2", wantTwo: true},
		{name: "two slots allow two entries", max: 2, first: "user_1", second: "user_1", wantTwo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			guard := pronunciation.NewInflightGuard(tt.max)
			require.True(t, guard.Acquire(tt.first))
			assert.Equal(t, tt.wantTwo, guard.Acquire(tt.second))
			guard.Release(tt.first)
			require.True(t, guard.Acquire(tt.first), "release frees the slot")
		})
	}
}

func TestInflightGuardConcurrent(t *testing.T) {
	guard := pronunciation.NewInflightGuard(1)
	var wg sync.WaitGroup
	var mu sync.Mutex
	acquired := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if guard.Acquire("user_1") {
				mu.Lock()
				acquired++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, acquired)
}
