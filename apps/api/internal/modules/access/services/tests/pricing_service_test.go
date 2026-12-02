// Public pricing catalog composition (spec §10): free limits, per-plan
// monthly limits, and the per-action cost table render from the policy
// snapshot plus the active plans list. A plan read failure is a 503
// policy_unavailable (paid surfaces fail closed).
package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
)

func TestPricingCatalogComposition(t *testing.T) {
	ctx := context.Background()
	plans := repomocks.NewMockPlanRepository(t)
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	costs := repomocks.NewMockActionCreditCostRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)

	plans.EXPECT().ListActive(mock.Anything).Return([]*models.Plan{
		{Plan: enums.SubscriptionPlanOneMonth, Months: 1, Amount: 99000, Currency: "VND", IsActive: true},
	}, nil).Once()
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
	costs.EXPECT().List(mock.Anything).Return([]*models.ActionCreditCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 4},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 1},
		{Action: enums.AccessActionStudyPlan, Credits: 2},
	}, nil).Once()

	policy := accessservices.NewPolicyService(fakeSubscriptions{}, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	require.NoError(t, policy.SnapshotCatalog(ctx))
	svc := accessservices.NewPricingService(plans, policy)
	out, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, 20, out.Free.Credits)
	require.Len(t, out.Plans, 1)
	assert.Equal(t, 100, out.Plans[0].Credits)
	assert.Equal(t, enums.UsagePeriodMonth, out.Plans[0].CreditsPeriod)
	require.Len(t, out.Costs, 4)
	assert.Equal(t, enums.AccessActionFreeTalkStart, out.Costs[0].Action)
	assert.Equal(t, 4, out.Costs[0].Credits)
	assert.Equal(t, enums.AccessActionScenarioStart, out.Costs[1].Action)
}

func TestPricingCatalogExposesPlanCreditsPeriod(t *testing.T) {
	ctx := context.Background()
	plans := repomocks.NewMockPlanRepository(t)
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	costs := repomocks.NewMockActionCreditCostRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)

	plans.EXPECT().ListActive(mock.Anything).Return([]*models.Plan{
		{Plan: enums.SubscriptionPlanOneMonth, Months: 2, Amount: 99_000, Currency: "USD", IsActive: true},
	}, nil).Once()
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 20, Period: enums.UsagePeriodMonth},
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodTotal},
	}, nil).Once()
	costs.EXPECT().List(mock.Anything).Return([]*models.ActionCreditCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 5},
		{Action: enums.AccessActionScenarioStart, Credits: 4},
		{Action: enums.AccessActionExamReview, Credits: 1},
		{Action: enums.AccessActionStudyPlan, Credits: 2},
	}, nil).Once()

	policy := accessservices.NewPolicyService(fakeSubscriptions{}, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	require.NoError(t, policy.SnapshotCatalog(ctx))
	svc := accessservices.NewPricingService(plans, policy)

	out, err := svc.Get(ctx)
	require.NoError(t, err)
	require.Len(t, out.Plans, 1)
	assert.Equal(t, enums.UsagePeriodTotal, out.Plans[0].CreditsPeriod)
	assert.Equal(t, 2, out.Plans[0].Months)
	assert.Equal(t, "USD", out.Plans[0].Currency)
}

func TestPricingCatalogPlanReadFailureIs503(t *testing.T) {
	plans := repomocks.NewMockPlanRepository(t)
	plans.EXPECT().ListActive(mock.Anything).Return(nil, errors.New("db down")).Once()
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	costs := repomocks.NewMockActionCreditCostRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)
	policy := accessservices.NewPolicyService(fakeSubscriptions{}, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	svc := accessservices.NewPricingService(plans, policy)
	out, err := svc.Get(context.Background())
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, http.StatusServiceUnavailable, appErr.Status)
	assert.Equal(t, common.CodePolicyUnavailable, appErr.Code)
	assert.Nil(t, out)
}
