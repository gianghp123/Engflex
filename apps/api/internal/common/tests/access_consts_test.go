package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/common"
)

func TestAccessLaunchConstants(t *testing.T) {
	assert.Equal(t, 20, common.DefaultFreeCredits)
	assert.Equal(t, 15, common.DefaultFreeTalkDurationMin)
	assert.Equal(t, 15, common.MaxFreeTalkDurationMin)
	assert.Equal(t, 10, common.MaxScenarioDurationMin)
	assert.Equal(t, 2*time.Minute, common.VoiceLeaseTTL)
	assert.Equal(t, 5*time.Minute, common.VoiceLiveStaleGrace)
	assert.Equal(t, 5*time.Minute, common.ReviewLeaseTTL)
	assert.Equal(t, time.Minute, common.SweeperInterval)
	assert.Less(t, common.SweeperBatch, 1000)
	assert.Greater(t, common.MaxPlanLimitValue, 1000, "room for a generous premium cap without allowing absurd values")
}
