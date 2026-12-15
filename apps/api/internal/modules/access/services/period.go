package services

import (
	"fmt"
	"time"

	"engflex-api/internal/common/enums"
)

// CycleBounds resolves a subscription-anchored monthly cycle (F2). The
// anchor is the local-midnight of the subscription's start date; shorter
// months clamp (a Jan 31 anchor cycles Feb 28, then Mar 31) — never the
// raw AddDate arithmetic, which normalizes Jan 31 + 1 month into March.
// idx is the cycle now falls in; start is that cycle's first instant;
// reset is the next cycle's first instant.
func CycleBounds(anchor, now time.Time, loc *time.Location) (int, time.Time, time.Time) {
	a := anchor.In(loc)
	n := now.In(loc)
	months := (n.Year()-a.Year())*12 + int(n.Month()) - int(a.Month())
	if n.Day() < clampDay(a.Day(), n.Year(), n.Month(), loc) {
		months--
	}
	if months < 0 {
		months = 0
	}
	return months, cycleStart(a, months, loc), cycleStart(a, months+1, loc)
}

// cycleKeyFor is the single cycle-key formatter (F2): paid principals cut
// sub:<id>:<idx>; everyone else (free, admin, NULL started_at, day/total
// periods) keeps the calendar keys. Exposed as CycleKeyForTests for the
// pure table tests; PolicyService.PeriodKeyFor and usage_service both
// delegate here so the two can never drift.
func cycleKeyFor(p Principal, period enums.UsagePeriod, now time.Time, loc *time.Location) string {
	if period == enums.UsagePeriodMonth && p.SubID != "" && !p.CycleAnchor.IsZero() {
		idx, _, _ := CycleBounds(p.CycleAnchor, now, loc)
		return fmt.Sprintf("sub:%s:%d", p.SubID, idx)
	}
	return periodKeyFor(period, now, loc)
}

// CycleKeyForTests exposes cycleKeyFor to the external tests package.
func CycleKeyForTests(p Principal, period enums.UsagePeriod, now time.Time, loc *time.Location) string {
	return cycleKeyFor(p, period, now, loc)
}

func clampDay(anchorDay, year int, month time.Month, loc *time.Location) int {
	return min(anchorDay, lastDay(year, month, loc))
}

func lastDay(year int, month time.Month, loc *time.Location) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
}

func cycleStart(anchor time.Time, months int, loc *time.Location) time.Time {
	first := time.Date(anchor.Year(), anchor.Month()+time.Month(months), 1, 0, 0, 0, 0, loc)
	day := clampDay(anchor.Day(), first.Year(), first.Month(), loc)
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, loc)
}
