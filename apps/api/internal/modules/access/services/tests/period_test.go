// period_test.go — the cycle math is pure and pinned exhaustively,
// including the Go AddDate normalization trap (Jan 31 + 1 month must NOT
// become March) and the NULL-started_at fallback.
package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	accessservices "engflex-api/internal/modules/access/services"
)

var periodLoc = mustPeriodLoc("Asia/Ho_Chi_Minh")

func mustPeriodLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

func periodAt(date string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", date, periodLoc)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCycleBounds(t *testing.T) {
	tests := []struct {
		name      string
		anchor    string // local datetime
		now       string
		wantIdx   int
		wantStart string
		wantReset string
	}{
		{name: "same month", anchor: "2026-12-15 00:00", now: "2026-12-20 10:00", wantIdx: 0,
			wantStart: "2026-12-15 00:00", wantReset: "2027-01-15 00:00"},
		{name: "next cycle on the anchor day boundary", anchor: "2026-12-15 00:00", now: "2027-01-15 00:00", wantIdx: 1,
			wantStart: "2027-01-15 00:00", wantReset: "2027-02-15 00:00"},
		{name: "day before boundary stays in previous cycle", anchor: "2026-12-15 00:00", now: "2027-01-14 23:59", wantIdx: 0,
			wantStart: "2026-12-15 00:00", wantReset: "2027-01-15 00:00"},
		{name: "jan 31 anchor clamps february, not march", anchor: "2026-01-31 00:00", now: "2026-02-28 12:00", wantIdx: 1,
			wantStart: "2026-02-28 00:00", wantReset: "2026-03-31 00:00"},
		{name: "after a clamped month the anchor day returns", anchor: "2026-01-31 00:00", now: "2026-03-10 00:00", wantIdx: 1,
			wantStart: "2026-02-28 00:00", wantReset: "2026-03-31 00:00"},
		{name: "the clamped cycle rolls on its own boundary", anchor: "2026-01-31 00:00", now: "2026-03-31 00:00", wantIdx: 2,
			wantStart: "2026-03-31 00:00", wantReset: "2026-04-30 00:00"},
		{name: "year wrap", anchor: "2026-11-05 00:00", now: "2027-02-04 23:59", wantIdx: 2,
			wantStart: "2027-01-05 00:00", wantReset: "2027-02-05 00:00"},
		{name: "anchor in the future clamps to cycle zero", anchor: "2026-12-30 00:00", now: "2026-12-15 00:00", wantIdx: 0,
			wantStart: "2026-12-30 00:00", wantReset: "2027-01-30 00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idx, start, reset := accessservices.CycleBounds(periodAt(tt.anchor), periodAt(tt.now), periodLoc)
			assert.Equal(t, tt.wantIdx, idx)
			require.True(t, start.Equal(periodAt(tt.wantStart)), "start %v", start)
			require.True(t, reset.Equal(periodAt(tt.wantReset)), "reset %v", reset)
		})
	}
}

func TestCyclePeriodKey(t *testing.T) {
	paid := accessservices.Principal{SubID: "sub-1", CycleAnchor: periodAt("2026-12-15 00:00"), Plan: enums.PlanKey1M}
	free := accessservices.Principal{Plan: enums.PlanKeyFree}
	now := periodAt("2027-01-20 00:00")
	assert.Equal(t, "sub:sub-1:1", accessservices.CycleKeyForTests(paid, enums.UsagePeriodMonth, now, periodLoc))
	assert.Equal(t, "2027-01", accessservices.CycleKeyForTests(free, enums.UsagePeriodMonth, now, periodLoc))
	assert.Equal(t, "all", accessservices.CycleKeyForTests(paid, enums.UsagePeriodTotal, now, periodLoc))
	// NULL started_at on a legacy sub row: zero anchor falls back to calendar.
	legacy := accessservices.Principal{SubID: "sub-2", Plan: enums.PlanKey1M}
	assert.Equal(t, "2027-01", accessservices.CycleKeyForTests(legacy, enums.UsagePeriodMonth, now, periodLoc))
}
