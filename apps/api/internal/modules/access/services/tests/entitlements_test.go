// /premium/me assembly (spec §10): plan, credit and voice views with
// remaining + resetAt, and the costs table for the pricing/upgrade surfaces.
package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/config"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/access/dtos/responses"
	accessservices "engflex-api/internal/modules/access/services"
)

// currentMonthKey matches the service's live period key in the app timezone.
// The fixtures used to hardcode "2026-11", which fails on the first of the
// next month because the service filters counters by the live key.
func currentMonthKey() string {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format("2006-01")
}

func TestMyEntitlementsShape(t *testing.T) {
	tests := []struct {
		name        string
		sub         *models.Subscription
		counters    []*models.UsageCounter
		wantPlan    enums.PlanKey
		wantCredits responses.CounterView
	}{
		{
			name: "paid user with usage",
			sub:  paidSub(enums.SubscriptionPlanOneMonth),
			counters: []*models.UsageCounter{
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: currentMonthKey(), Used: 12},
				{UserID: "user_1", CounterKey: enums.CounterKindVoiceSession, PeriodKey: currentMonthKey(), Used: 3},
			},
			wantPlan:    enums.PlanKey1M,
			wantCredits: responses.CounterView{Limit: 100, Used: 12, Reserved: 0, Remaining: 88},
		},
		{
			name:        "free user with no usage",
			counters:    []*models.UsageCounter{},
			wantPlan:    enums.PlanKeyFree,
			wantCredits: responses.CounterView{Limit: 30, Used: 0, Reserved: 0, Remaining: 30},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
				{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 30, Period: enums.UsagePeriodMonth},
				{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindVoiceSession, IsEnabled: true, LimitValue: 7, Period: enums.UsagePeriodMonth},
				{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodMonth},
				{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindVoiceSession, IsEnabled: true, LimitValue: 60, Period: enums.UsagePeriodMonth},
			}, nil).Once()
			counters.EXPECT().ListByUser(mock.Anything, "user_1").Return(tt.counters, nil).Once()

			svc := accessservices.NewEntitlementsService(
				newPolicyFor(t, fakeSubscriptions{sub: tt.sub}, counters, limits),
				repomocks.NewMockUsageEventRepository(t))

			got, err := svc.MyEntitlements(context.Background(), "user_1", false)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPlan, got.Plan)
			// ResetAt is clock-derived, so it is asserted separately from
			// the count fields: present for rolling periods.
			assert.Equal(t, tt.wantCredits.Limit, got.Credits.Limit)
			assert.Equal(t, tt.wantCredits.Used, got.Credits.Used)
			assert.Equal(t, tt.wantCredits.Reserved, got.Credits.Reserved)
			assert.Equal(t, tt.wantCredits.Remaining, got.Credits.Remaining)
			require.NotNil(t, got.Credits.ResetAt, "resetAt must be present for period limits")
			require.NotNil(t, got.Voice.ResetAt, "resetAt must be present for period limits")
			assert.NotEmpty(t, got.Costs, "costs table for the pricing surfaces")
		})
	}
}

func newPolicyFor(t *testing.T, subs accessservices.SubscriptionPlanSource, counters *repomocks.MockUsageCounterRepository, limits *repomocks.MockPlanFeatureLimitRepository) *accessservices.PolicyService {
	t.Helper()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return(defaultCostRows(), nil).Maybe()
	return accessservices.NewPolicyService(subs, counters, limits, costs, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
}
