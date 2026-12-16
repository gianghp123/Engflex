// GET /premium/usage assembly (spec §10): plan plus keyed counter views,
// the costs table, and the settled-charge history tail (committed +
// reserved, newest first, paginated). Action names derive from the charged
// entity; holds explain missing credits while released/expired rows never
// appear (the repo query pins the status filter, asserted here by the
// expected call args).
package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/access/dtos/requests"
	"engflex-api/internal/modules/access/dtos/responses"
	accessservices "engflex-api/internal/modules/access/services"
)

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}

func usageCatalog() []*models.PlanFeatureLimit {
	return []*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 20, Period: enums.UsagePeriodMonth},
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodMonth},
	}
}

func newUsageSvc(t *testing.T, subs accessservices.SubscriptionPlanSource, counters *repomocks.MockUsageCounterRepository, limits *repomocks.MockPlanFeatureLimitRepository, events *repomocks.MockUsageEventRepository) *accessservices.EntitlementsService {
	t.Helper()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return(defaultCostRows(), nil).Maybe()
	return accessservices.NewEntitlementsService(
		accessservices.NewPolicyService(subs, counters, limits, costs, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"}),
		events)
}

func freeUsageMocks(t *testing.T) (*repomocks.MockUsageCounterRepository, *repomocks.MockPlanFeatureLimitRepository, *repomocks.MockUsageEventRepository) {
	t.Helper()
	counters := repomocks.NewMockUsageCounterRepository(t)
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Maybe()
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{}, nil).Maybe()
	return counters, limits, events
}

func TestMyEntitlementsPendingStackUsesCoveringPlanAndCycle(t *testing.T) {
	now := time.Now().UTC()
	oldStart := now.AddDate(0, 0, -10)
	oldEnd := now.AddDate(0, 0, 20)
	futureStart := oldEnd
	planEnd := futureStart.AddDate(0, 3, 0)
	planSub := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000b", UserID: "user_1", Plan: "3m",
		Status: enums.SubscriptionStatusActive, StartedAt: &futureStart, ExpiresAt: &planEnd,
	}
	coverSub := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000a", UserID: "user_1", Plan: "1m",
		Status: enums.SubscriptionStatusActive, StartedAt: &oldStart, ExpiresAt: &oldEnd,
	}

	subs := repomocks.NewMockSubscriptionRepository(t)
	subs.EXPECT().GetActiveByUserID(mock.Anything, "user_1").Return(planSub, nil).Once()
	subs.EXPECT().GetCoveringByUserID(mock.Anything, "user_1", mock.Anything).Return(coverSub, nil).Once()
	counters := repomocks.NewMockUsageCounterRepository(t)
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{{
		UserID: "user_1", CounterKey: enums.CounterKindAICredit,
		PeriodKey: "sub:" + coverSub.ID + ":0", Used: 99,
	}}, nil).Once()
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Maybe()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return(defaultCostRows(), nil).Maybe()
	events := repomocks.NewMockUsageEventRepository(t)

	svc := accessservices.NewEntitlementsService(
		accessservices.NewPolicyService(subs, counters, limits, costs, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"}),
		events)
	out, err := svc.MyEntitlements(context.Background(), "user_1", false)
	require.NoError(t, err)
	assert.Equal(t, enums.PlanKey1M, out.Plan, "the covering plan remains active until its window ends")
	require.NotNil(t, out.ExpiresAt)
	assert.True(t, out.ExpiresAt.Equal(oldEnd), "expiry is the covering plan window end")
	assert.Equal(t, 100, out.Credits.Limit, "the covering plan limit applies until its window ends")
	assert.Equal(t, 99, out.Credits.Used, "usage is preserved")
	assert.Equal(t, 1, out.Credits.Remaining)
	require.NotNil(t, out.Credits.ResetAt)
	assert.True(t, out.Credits.ResetAt.After(time.Now()), "reset stays the covering cycle boundary")
}

func TestMyUsageHistoryForwardsFilters(t *testing.T) {
	counters, limits, events := freeUsageMocks(t)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	filter := repositories.UsageEventFilter{
		Statuses: []enums.UsageEventStatus{enums.UsageEventStatusCommitted},
		Action:   enums.AccessActionFreeTalkStart,
		From:     &from,
		Limit:    20,
		Offset:   0,
	}
	events.EXPECT().ListHistory(mock.Anything, "user_1", filter).
		Return([]*models.UsageEvent{}, nil).Once()
	events.EXPECT().CountHistory(mock.Anything, "user_1", filter).
		Return(int64(0), nil).Once()

	svc := newUsageSvc(t, fakeSubscriptions{}, counters, limits, events)
	_, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{
		Page: 1, PageSize: 20,
		Action: enums.AccessActionFreeTalkStart,
		Status: enums.UsageEventStatusCommitted,
		From:   from.Format(time.RFC3339),
	})
	require.NoError(t, err)
}

func TestMyUsageHistoryRendersEventAction(t *testing.T) {
	counters, limits, events := freeUsageMocks(t)
	created := time.Now().UTC().Truncate(time.Second)
	events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).Return([]*models.UsageEvent{
		{ID: "evt-1", UserID: "user_1", Action: enums.AccessActionExamReview, Amount: 2,
			Status: enums.UsageEventStatusCommitted, RefType: enums.UsageRefTypeExamAttempt, RefID: "ref-1", CreatedAt: created},
		{ID: "evt-2", UserID: "user_1", Action: enums.AccessActionFreeTalkStart, Amount: 1,
			Status: enums.UsageEventStatusReserved, RefType: enums.UsageRefTypeConversation, RefID: "ref-2", CreatedAt: created},
	}, nil).Once()
	events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(2), nil).Once()

	svc := newUsageSvc(t, fakeSubscriptions{}, counters, limits, events)
	got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, got.History.Items, 2)
	assert.Equal(t, string(enums.AccessActionExamReview), got.History.Items[0].Action, "history renders the ledger action, never a re-derived name")
	assert.Equal(t, 2, got.History.Items[0].Credits, "the row is amount-misleading on purpose: old amount-sniffing would render study_plan")
	assert.Equal(t, string(enums.AccessActionFreeTalkStart), got.History.Items[1].Action)
	assert.Equal(t, enums.UsageEventStatusReserved, got.History.Items[1].Status)
}

func TestMyUsageHistoryPagination(t *testing.T) {
	tests := []struct {
		name           string
		page, pageSize int
		wantLimit      int
		wantOffset     int
		wantPage       int
		wantPageSize   int
	}{
		{name: "first page has no offset", page: 1, pageSize: 20, wantLimit: 20, wantOffset: 0, wantPage: 1, wantPageSize: 20},
		{name: "later pages offset by limit", page: 3, pageSize: 7, wantLimit: 7, wantOffset: 14, wantPage: 3, wantPageSize: 7},
		{name: "pageSize capped at 100", page: 1, pageSize: 500, wantLimit: 100, wantOffset: 0, wantPage: 1, wantPageSize: 100},
		{name: "page below 1 clamps to 1", page: 0, pageSize: 20, wantLimit: 20, wantOffset: 0, wantPage: 1, wantPageSize: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters, limits, events := freeUsageMocks(t)
			f := repositories.UsageEventFilter{
				Statuses: []enums.UsageEventStatus{enums.UsageEventStatusCommitted, enums.UsageEventStatusReserved},
				Limit:    tt.wantLimit,
				Offset:   tt.wantOffset,
			}
			events.EXPECT().ListHistory(mock.Anything, "user_1", f).Return([]*models.UsageEvent{}, nil).Once()
			events.EXPECT().CountHistory(mock.Anything, "user_1", f).Return(int64(42), nil).Once()

			svc := newUsageSvc(t, fakeSubscriptions{}, counters, limits, events)
			got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: tt.page, PageSize: tt.pageSize})
			require.NoError(t, err)
			assert.Equal(t, enums.PlanKeyFree, got.Plan)
			assert.Equal(t, tt.wantPage, got.History.Page)
			assert.Equal(t, tt.wantPageSize, got.History.PageSize)
			assert.Equal(t, int64(42), got.History.Total)
			assert.NotNil(t, got.History.Items, "history items serialize as [] never null")
			assert.NotEmpty(t, got.Costs, "costs table rides along on the usage view")
		})
	}
}

func TestMyUsageCountersMirrorMe(t *testing.T) {
	t.Run("monthly plan matches the live period key", func(t *testing.T) {
		policy := accessservices.NewPolicyService(fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
			repomocks.NewMockUsageCounterRepository(t),
			repomocks.NewMockPlanFeatureLimitRepository(t),
			repomocks.NewMockActionCreditCostRepository(t),
			config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
		monthKey := policy.PeriodKey(enums.UsagePeriodMonth, time.Now().UTC())

		counters := repomocks.NewMockUsageCounterRepository(t)
		limits := repomocks.NewMockPlanFeatureLimitRepository(t)
		events := repomocks.NewMockUsageEventRepository(t)
		limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
		counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
			{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: monthKey, Used: 12},
			{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2000-01", Used: 999},
		}, nil).Once()
		events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
			Return([]*models.UsageEvent{}, nil).Once()
		events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

		svc := newUsageSvc(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)}, counters, limits, events)
		got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
		require.NoError(t, err)
		assert.Equal(t, enums.PlanKey1M, got.Plan)
		assert.Equal(t, 100, got.Counters[0].Limit)
		assert.Equal(t, 12, got.Counters[0].Used, "stale-period rows are ignored")
		assert.Equal(t, 88, got.Counters[0].Remaining)
		require.NotNil(t, got.Counters[0].ResetAt)
	})

	t.Run("current period grant extends limit and is ignored after rollover", func(t *testing.T) {
		policy := accessservices.NewPolicyService(fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
			repomocks.NewMockUsageCounterRepository(t),
			repomocks.NewMockPlanFeatureLimitRepository(t),
			repomocks.NewMockActionCreditCostRepository(t),
			config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
		monthKey := policy.PeriodKey(enums.UsagePeriodMonth, time.Now().UTC())

		counters := repomocks.NewMockUsageCounterRepository(t)
		limits := repomocks.NewMockPlanFeatureLimitRepository(t)
		events := repomocks.NewMockUsageEventRepository(t)
		limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
		counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
			{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: monthKey, Used: 12, Granted: 5},
			{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2000-01", Granted: 99},
		}, nil).Once()
		events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
			Return([]*models.UsageEvent{}, nil).Once()
		events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

		svc := newUsageSvc(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)}, counters, limits, events)
		got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
		require.NoError(t, err)
		assert.Equal(t, 105, got.Counters[0].Limit)
		assert.Equal(t, 93, got.Counters[0].Remaining)
	})
}

func TestMyUsageAdminMirrorsMe(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return(defaultCostRows(), nil).Once()
	// No counter read: admins bypass metering with zero views, like /premium/me.
	events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
		Return([]*models.UsageEvent{}, nil).Once()
	events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

	svc := accessservices.NewEntitlementsService(
		accessservices.NewPolicyService(fakeSubscriptions{},
			repomocks.NewMockUsageCounterRepository(t), limits, costs,
			config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"}),
		events)
	got, err := svc.MyUsage(context.Background(), "user_1", true, requests.ListUsage{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, enums.PlanKeyAdmin, got.Plan)
	for _, c := range got.Counters {
		assert.Zero(t, c.Limit, "admin plan carries zero limits like /premium/me")
		assert.Zero(t, c.Used)
		assert.Zero(t, c.Reserved)
		assert.Zero(t, c.Remaining)
		assert.Nil(t, c.ResetAt)
	}
}

func TestMyUsageStoreFailures(t *testing.T) {
	tests := []struct {
		name    string
		counter error
		history error
		count   error
	}{
		{name: "counters down", counter: errors.New("db down")},
		{name: "history list down", history: errors.New("db down")},
		{name: "history count down", count: errors.New("db down")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
			if tt.counter != nil {
				counters.EXPECT().ListByUser(mock.Anything, "user_1").Return(nil, tt.counter).Once()
			} else {
				counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{}, nil).Once()
			}
			if tt.counter == nil {
				if tt.history != nil {
					events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
						Return(nil, tt.history).Once()
				} else {
					events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
						Return([]*models.UsageEvent{}, nil).Once()
				}
			}
			if tt.counter == nil && tt.history == nil {
				if tt.count != nil {
					events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), tt.count).Once()
				} else {
					events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()
				}
			}

			svc := newUsageSvc(t, fakeSubscriptions{}, counters, limits, events)
			_, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
			appErr := requireAppError(t, err, http.StatusServiceUnavailable)
			assert.Equal(t, common.CodePolicyUnavailable, appErr.Code)
		})
	}
}

// TestUsageCostsComeFromPolicy pins the Task 3 consumer contract: both
// Costs tables render the policy catalog snapshot (zero included), never
// hardcoded literals.
func TestUsageCostsComeFromPolicy(t *testing.T) {
	counters := repomocks.NewMockUsageCounterRepository(t)
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Maybe()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return([]*models.ActionCreditCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 4},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 0},
		{Action: enums.AccessActionStudyPlan, Credits: 6},
	}, nil).Maybe()
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{}, nil).Maybe()
	events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
		Return([]*models.UsageEvent{}, nil).Maybe()
	events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Maybe()

	policy := accessservices.NewPolicyService(fakeSubscriptions{}, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	svc := accessservices.NewEntitlementsService(policy, events)

	got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, []responses.ActionCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 4},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 0},
		{Action: enums.AccessActionStudyPlan, Credits: 6},
	}, got.Costs)

	me, err := svc.MyEntitlements(context.Background(), "user_1", false)
	require.NoError(t, err)
	assert.Equal(t, got.Costs, me.Costs, "both Costs tables render the same snapshot")
}

// TestMyUsageIncludesSubscriptionWindow pins the usage-page plan/expiry
// card: a paid user's StartedAt/ExpiresAt must come from the same
// subscription row MyEntitlements.ExpiresAt reads, and a free user (no
// subscription row) must see both fields stay nil rather than zero-valued.
func TestMyUsageIncludesSubscriptionWindow(t *testing.T) {
	t.Run("paid plan has window", func(t *testing.T) {
		started := time.Now().AddDate(0, -1, 0)
		expires := time.Now().AddDate(0, 1, 0)
		sub := &models.Subscription{
			Plan: enums.SubscriptionPlanOneMonth, Status: enums.SubscriptionStatusActive,
			StartedAt: &started, ExpiresAt: &expires,
		}
		counters, limits, events := freeUsageMocks(t)
		events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
			Return([]*models.UsageEvent{}, nil).Once()
		events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

		svc := newUsageSvc(t, fakeSubscriptions{sub: sub}, counters, limits, events)
		got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})

		require.NoError(t, err)
		require.NotNil(t, got.StartedAt)
		require.NotNil(t, got.ExpiresAt)
		assert.True(t, got.StartedAt.Equal(started))
		assert.True(t, got.ExpiresAt.Equal(expires))
	})

	t.Run("free plan window stays nil", func(t *testing.T) {
		counters, limits, events := freeUsageMocks(t)
		events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
			Return([]*models.UsageEvent{}, nil).Once()
		events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

		svc := newUsageSvc(t, fakeSubscriptions{}, counters, limits, events)
		got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})

		require.NoError(t, err)
		assert.Nil(t, got.StartedAt)
		assert.Nil(t, got.ExpiresAt)
	})
}

func TestMyUsageIncludesUpcomingSubscriptions(t *testing.T) {
	now := time.Now().UTC()
	startA := now.AddDate(0, 0, -10)
	endA := now.AddDate(0, 0, 20)
	startB := endA
	endB := startB.AddDate(0, 3, 0)
	startC := endB
	endC := startC.AddDate(0, 12, 0)
	subA := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000a", UserID: "user_1",
		Plan: enums.SubscriptionPlanOneMonth, Status: enums.SubscriptionStatusActive,
		StartedAt: &startA, ExpiresAt: &endA,
	}
	subB := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000b", UserID: "user_1",
		Plan: enums.SubscriptionPlanThreeMonth, Status: enums.SubscriptionStatusActive,
		StartedAt: &startB, ExpiresAt: &endB,
	}
	subC := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000c", UserID: "user_1",
		Plan: enums.SubscriptionPlanTwelveMonth, Status: enums.SubscriptionStatusActive,
		StartedAt: &startC, ExpiresAt: &endC,
	}
	counters, limits, events := freeUsageMocks(t)
	events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
		Return([]*models.UsageEvent{}, nil).Once()
	events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

	svc := newUsageSvc(t,
		fakeSubscriptions{sub: subC, covering: subA, active: []*models.Subscription{subA, subB, subC}},
		counters, limits, events)
	got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, enums.PlanKey1M, got.Plan, "the covering plan is current")
	require.NotNil(t, got.StartedAt)
	require.NotNil(t, got.ExpiresAt)
	assert.True(t, got.StartedAt.Equal(startA))
	assert.True(t, got.ExpiresAt.Equal(endA))
	require.NotNil(t, got.PaidThrough)
	assert.True(t, got.PaidThrough.Equal(endC), "paid through is the latest stacked expiry")
	require.Len(t, got.Upcoming, 2, "future stacked windows are listed, current is not")
	assert.Equal(t, enums.SubscriptionPlanThreeMonth, got.Upcoming[0].Plan)
	require.NotNil(t, got.Upcoming[0].StartedAt)
	assert.True(t, got.Upcoming[0].StartedAt.Equal(startB))
	assert.Equal(t, enums.SubscriptionPlanTwelveMonth, got.Upcoming[1].Plan)
	require.NotNil(t, got.Upcoming[1].ExpiresAt)
	assert.True(t, got.Upcoming[1].ExpiresAt.Equal(endC))
}

// TestMyUsageCountersUseSubscriptionCycle pins the F2 view filter: a paid
// user's counters match by subscription-cycle key, so a cycle row counts
// while a stale calendar row is ignored, and the counter ResetAt is the
// cycle boundary.
func TestMyUsageCountersUseSubscriptionCycle(t *testing.T) {
	anchor := periodAt("2026-12-15 00:00")
	now := time.Now().UTC()
	paid := accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M, SubID: "sub-7", CycleAnchor: anchor}
	cycleKey := accessservices.CycleKeyForTests(paid, enums.UsagePeriodMonth, now, periodLoc)
	calendarKey := now.In(periodLoc).Format("2006-01")
	_, _, wantReset := accessservices.CycleBounds(anchor, now, periodLoc)

	counters := repomocks.NewMockUsageCounterRepository(t)
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: cycleKey, Used: 12},
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: calendarKey, Used: 999},
	}, nil).Once()
	events.EXPECT().ListHistory(mock.Anything, "user_1", mock.Anything).
		Return([]*models.UsageEvent{}, nil).Once()
	events.EXPECT().CountHistory(mock.Anything, "user_1", mock.Anything).Return(int64(0), nil).Once()

	sub := &models.Subscription{
		ID: "sub-7", Plan: enums.SubscriptionPlanOneMonth,
		Status: enums.SubscriptionStatusActive, StartedAt: &anchor,
	}
	svc := newUsageSvc(t, fakeSubscriptions{sub: sub}, counters, limits, events)
	got, err := svc.MyUsage(context.Background(), "user_1", false, requests.ListUsage{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, got.Counters, 1)
	assert.Equal(t, 12, got.Counters[0].Used, "the cycle row counts; the stale calendar row is ignored")
	assert.Equal(t, 88, got.Counters[0].Remaining)
	require.NotNil(t, got.Counters[0].ResetAt)
	assert.True(t, got.Counters[0].ResetAt.Equal(wantReset),
		"counter reset follows the cycle boundary %v, got %v", wantReset, got.Counters[0].ResetAt)
}
