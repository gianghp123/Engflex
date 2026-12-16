package tests

import (
	"testing"
	"time"

	"engflex-api/internal/modules/vocabulary/services"
	"github.com/stretchr/testify/assert"
)

// The study day runs 04:00 to 04:00 in the learner's local time (engclaw
// convention): reviews at 03:00 local belong to the previous day's caps.
// tzOffsetMin is the client's JS getTimezoneOffset() value negated — a
// UTC+7 learner sends -420? No: getTimezoneOffset() is minutes BEHIND UTC
// (UTC+7 → -420), and the API negates it back to +420. These cases pin the
// 04:00 boundary in both.
func TestStudyDayStart(t *testing.T) {
	utc, _ := time.LoadLocation("UTC")
	cases := []struct {
		name        string
		now         string
		tzOffsetMin int
		want        string
	}{
		{name: "exactly 04:00 local opens the new day", now: "2026-12-15T04:00:00Z", tzOffsetMin: 0, want: "2026-12-15T04:00:00Z"},
		{name: "03:59 local belongs to yesterday", now: "2026-12-15T03:59:00Z", tzOffsetMin: 0, want: "2026-12-14T04:00:00Z"},
		{name: "04:01 local is already today", now: "2026-12-15T04:01:00Z", tzOffsetMin: 0, want: "2026-12-15T04:00:00Z"},
		{
			name:        "UTC+7 learner at 03:59 local (20:59 UTC) is yesterday",
			now:         "2026-12-15T20:59:00Z",
			tzOffsetMin: 420,
			want:        "2026-12-14T21:00:00Z", // local 2026-12-14 04:00
		},
		{
			name:        "UTC+7 learner at 04:00 local (21:00 UTC) is today",
			now:         "2026-12-15T21:00:00Z",
			tzOffsetMin: 420,
			want:        "2026-12-15T21:00:00Z", // local 2026-12-15 04:00
		},
		{
			name:        "UTC-5 learner at 03:59 local (08:59 UTC) is yesterday",
			now:         "2026-12-15T08:59:00Z",
			tzOffsetMin: -300,
			want:        "2026-12-14T09:00:00Z", // local 2026-12-14 04:00
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.ParseInLocation(time.RFC3339, tc.now, utc)
			assert.NoError(t, err)
			want, err := time.ParseInLocation(time.RFC3339, tc.want, utc)
			assert.NoError(t, err)
			assert.Equal(t, want, services.StudyDayStart(now, tc.tzOffsetMin))
		})
	}
}
