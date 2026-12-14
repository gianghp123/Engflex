package services

import (
	"time"
)

// StudyDayStart returns the instant the learner's study day began: 04:00 in
// their local time (engclaw convention), given the client's UTC offset in
// minutes. The client sends the negated JS getTimezoneOffset() value, so a
// UTC+7 learner arrives as +420. Daily caps bucket grades against this day.
func StudyDayStart(now time.Time, tzOffsetMin int) time.Time {
	shifted := now.UTC().Add(time.Duration(tzOffsetMin) * time.Minute)
	start := time.Date(shifted.Year(), shifted.Month(), shifted.Day(), 4, 0, 0, 0, time.UTC)
	if start.After(shifted) {
		start = start.AddDate(0, 0, -1)
	}
	return start.Add(-time.Duration(tzOffsetMin) * time.Minute)
}
