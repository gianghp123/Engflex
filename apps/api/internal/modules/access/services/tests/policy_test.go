// Pure policy tests (spec §14 "Unit"): every plan/action/edge. Evaluate is
// deterministic and side-effect free — the whole entitlement contract is
// pinned here without a single mock.
package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	accessservices "engflex-api/internal/modules/access/services"
)

func limit(enabled bool, value int, period enums.UsagePeriod) accessservices.Limit {
	return accessservices.Limit{Enabled: enabled, Value: value, Period: period}
}

func premiumLimits() map[enums.CounterKind]accessservices.Limit {
	return map[enums.CounterKind]accessservices.Limit{
		enums.CounterKindAICredit: limit(true, 100, enums.UsagePeriodMonth),
	}
}

func creditUsage(credits int) accessservices.UsageSnapshot {
	return accessservices.UsageSnapshot{
		enums.CounterKindAICredit: {Used: credits, Reserved: 0},
	}
}

func TestActionCharges(t *testing.T) {
	tests := []struct {
		name   string
		action accessservices.Action
		want   []accessservices.Charge
	}{
		{name: "free talk charges five credits", action: accessservices.ActionFreeTalkStart,
			want: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}}},
		{name: "scenario charges four credits", action: accessservices.ActionScenarioStart,
			want: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 4}}},
		{name: "exam review is one credit", action: accessservices.ActionExamReview,
			want: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}},
		{name: "study plan is two credits", action: accessservices.ActionStudyPlan,
			want: []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}}},
		{name: "writing score is completion critical free", action: accessservices.ActionWritingScore, want: nil},
		{name: "pronunciation is completion critical free", action: accessservices.ActionPronunciation, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, accessservices.DefaultCharges(tt.action))
		})
	}
}

func TestCreditCost(t *testing.T) {
	tests := []struct {
		name   string
		action accessservices.Action
		want   int
	}{
		{name: "free talk start costs five credits", action: accessservices.ActionFreeTalkStart, want: 5},
		{name: "scenario start costs four credits", action: accessservices.ActionScenarioStart, want: 4},
		{name: "exam review costs one credit", action: accessservices.ActionExamReview, want: 1},
		{name: "study plan costs two credits", action: accessservices.ActionStudyPlan, want: 2},
		{name: "writing score is free", action: accessservices.ActionWritingScore, want: 0},
		{name: "pronunciation is free", action: accessservices.ActionPronunciation, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, accessservices.DefaultCreditCost(tt.action))
		})
	}
}

func TestDefaultCreditCostMatchesLaunchValues(t *testing.T) {
	assert.Equal(t, 5, accessservices.DefaultCreditCost(accessservices.ActionFreeTalkStart))
	assert.Equal(t, 4, accessservices.DefaultCreditCost(accessservices.ActionScenarioStart))
	assert.Equal(t, 1, accessservices.DefaultCreditCost(accessservices.ActionExamReview))
	assert.Equal(t, 2, accessservices.DefaultCreditCost(accessservices.ActionStudyPlan))
	assert.Equal(t, 0, accessservices.DefaultCreditCost(accessservices.ActionWritingScore))
	assert.Equal(t, 0, accessservices.DefaultCreditCost(accessservices.ActionPronunciation))
}

func TestEvaluateMatrix(t *testing.T) {
	tests := []struct {
		name      string
		p         accessservices.Principal
		action    accessservices.Action
		limits    map[enums.CounterKind]accessservices.Limit
		usage     accessservices.UsageSnapshot
		wantAllow bool
		wantCode  string
	}{
		{name: "admin always bypasses", p: accessservices.Principal{Plan: enums.PlanKeyAdmin, IsAdmin: true},
			action: accessservices.ActionFreeTalkStart, limits: premiumLimits(), usage: creditUsage(999),
			wantAllow: true, wantCode: "admin_bypass"},
		{name: "premium voice allowed under the credit cap", p: accessservices.Principal{Plan: enums.PlanKey1M},
			action: accessservices.ActionFreeTalkStart, limits: premiumLimits(), usage: creditUsage(90),
			wantAllow: true},
		{name: "credits exhausted denies insufficient_credits", p: accessservices.Principal{Plan: enums.PlanKey1M},
			action: accessservices.ActionFreeTalkStart, limits: premiumLimits(), usage: creditUsage(96),
			wantAllow: false, wantCode: "insufficient_credits"},
		{name: "exam review needs only credits", p: accessservices.Principal{Plan: enums.PlanKey1M},
			action: accessservices.ActionExamReview, limits: premiumLimits(), usage: creditUsage(100),
			wantAllow: false, wantCode: "insufficient_credits"},
		{name: "study plan needs two credits", p: accessservices.Principal{Plan: enums.PlanKey1M},
			action: accessservices.ActionStudyPlan, limits: premiumLimits(), usage: creditUsage(99),
			wantAllow: false, wantCode: "insufficient_credits"},
		{name: "free writing score is always allowed", p: accessservices.Principal{Plan: enums.PlanKeyFree},
			action: accessservices.ActionWritingScore, limits: map[enums.CounterKind]accessservices.Limit{}, usage: nil,
			wantAllow: true},
		{name: "disabled counter denies feature_not_in_plan", p: accessservices.Principal{Plan: enums.PlanKeyFree},
			action: accessservices.ActionFreeTalkStart,
			limits: map[enums.CounterKind]accessservices.Limit{
				enums.CounterKindAICredit: limit(false, 20, enums.UsagePeriodMonth),
			}, usage: creditUsage(0),
			wantAllow: false, wantCode: "feature_not_in_plan"},
		{name: "missing limit row denies feature_not_in_plan", p: accessservices.Principal{Plan: enums.PlanKeyFree},
			action: accessservices.ActionExamReview, limits: map[enums.CounterKind]accessservices.Limit{}, usage: nil,
			wantAllow: false, wantCode: "feature_not_in_plan"},
		{name: "reserved holds count toward the limit", p: accessservices.Principal{Plan: enums.PlanKeyFree},
			action:    accessservices.ActionExamReview,
			limits:    map[enums.CounterKind]accessservices.Limit{enums.CounterKindAICredit: limit(true, 20, enums.UsagePeriodMonth)},
			usage:     accessservices.UsageSnapshot{enums.CounterKindAICredit: {Used: 19, Reserved: 1}},
			wantAllow: false, wantCode: "insufficient_credits"},
		{name: "total periods enforce like any limit", p: accessservices.Principal{Plan: enums.PlanKeyFree},
			action: accessservices.ActionExamReview,
			limits: map[enums.CounterKind]accessservices.Limit{
				enums.CounterKindAICredit: limit(true, 20, enums.UsagePeriodTotal),
			}, usage: accessservices.UsageSnapshot{enums.CounterKindAICredit: {Used: 20, Reserved: 0}},
			wantAllow: false, wantCode: "insufficient_credits"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := accessservices.Evaluate(tt.p, tt.action, accessservices.DefaultCharges(tt.action), tt.limits, tt.usage)
			require.Equal(t, tt.wantAllow, d.Allow)
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, d.Code)
			}
			if d.Allow {
				switch tt.action {
				case accessservices.ActionFreeTalkStart:
					assert.Equal(t, []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}}, d.Charges)
				case accessservices.ActionScenarioStart:
					assert.Equal(t, []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 4}}, d.Charges)
				}
			}
		})
	}
}

func TestEvaluateEffectiveLimitIncludesGrants(t *testing.T) {
	limits := map[enums.CounterKind]accessservices.Limit{
		enums.CounterKindAICredit: limit(true, 20, enums.UsagePeriodMonth),
	}
	tests := []struct {
		name          string
		usage         accessservices.UsageSnapshot
		wantAllow     bool
		wantLimit     int
		wantRemaining int
	}{
		{
			name: "grant extends allowance beyond plan limit",
			usage: accessservices.UsageSnapshot{
				enums.CounterKindAICredit: {Used: 20, Granted: 5},
			},
			wantAllow: true, wantLimit: 25,
		},
		{
			name: "grant is usable with zero usage",
			usage: accessservices.UsageSnapshot{
				enums.CounterKindAICredit: {Used: 0, Granted: 5},
			},
			wantAllow: true, wantLimit: 25,
		},
		{
			name: "denial reports effective limit and remaining",
			usage: accessservices.UsageSnapshot{
				enums.CounterKindAICredit: {Used: 22, Granted: 1},
			},
			wantAllow: false, wantLimit: 21, wantRemaining: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := accessservices.Evaluate(
				accessservices.Principal{Plan: enums.PlanKeyFree},
				accessservices.ActionExamReview, accessservices.DefaultCharges(accessservices.ActionExamReview),
				limits, tt.usage)
			require.Equal(t, tt.wantAllow, d.Allow)
			assert.Equal(t, tt.wantLimit, d.Limit)
			if !tt.wantAllow {
				assert.Equal(t, common.CodeInsufficientCredits, d.Code)
				assert.Equal(t, tt.wantRemaining, d.Remaining)
			}
		})
	}
}

func TestEvaluateReportsTightestRemaining(t *testing.T) {
	// 95/100 credits used, a 5-credit free talk: the credit counter is the
	// only limiter and it reports zero remaining.
	d := accessservices.Evaluate(
		accessservices.Principal{Plan: enums.PlanKey1M},
		accessservices.ActionFreeTalkStart, accessservices.DefaultCharges(accessservices.ActionFreeTalkStart), premiumLimits(),
		creditUsage(95))
	require.True(t, d.Allow)
	assert.Equal(t, enums.CounterKindAICredit, d.LimitingCounter)
	assert.Equal(t, 0, d.Remaining)
}

func TestDefaultLimitsMatchSpecLaunchValues(t *testing.T) {
	// The boot fallback snapshot when the DB is unreachable (spec §5.6).
	got := accessservices.DefaultLimits()
	require.Equal(t, common.DefaultFreeCredits, got[enums.PlanKeyFree][enums.CounterKindAICredit].Value)
	for _, plan := range []enums.PlanKey{enums.PlanKey1M, enums.PlanKey3M, enums.PlanKey12M} {
		require.Equal(t, 100, got[plan][enums.CounterKindAICredit].Value)
	}
}
