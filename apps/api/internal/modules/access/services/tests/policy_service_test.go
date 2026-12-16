// PolicyService contract: plan resolution order (paid subscription, else
// free), snapshot fallback to defaults when the catalog is unreachable,
// fail-closed Decide for paid AI when the usage store is down, and period
// math in the configured timezone.
package tests

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/logger"
	accessservices "engflex-api/internal/modules/access/services"
)

type fakeSubscriptions struct {
	sub        *models.Subscription
	err        error
	covering   *models.Subscription
	coveringEr error
	active     []*models.Subscription
}

func (f fakeSubscriptions) GetActiveByUserID(ctx context.Context, userID string) (*models.Subscription, error) {
	return f.sub, f.err
}

func (f fakeSubscriptions) GetCoveringByUserID(ctx context.Context, userID string, at time.Time) (*models.Subscription, error) {
	return f.covering, f.coveringEr
}

func (f fakeSubscriptions) ListActiveByUserID(ctx context.Context, userID string) ([]*models.Subscription, error) {
	return f.active, nil
}

func paidSub(plan enums.SubscriptionPlan) *models.Subscription {
	ends := time.Now().AddDate(0, 1, 0)
	return &models.Subscription{Plan: plan, Status: enums.SubscriptionStatusActive, ExpiresAt: &ends}
}

func defaultCostRows() []*models.ActionCreditCost {
	return []*models.ActionCreditCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 1},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 1},
		{Action: enums.AccessActionStudyPlan, Credits: 2},
	}
}

func newPolicy(t *testing.T, subs accessservices.SubscriptionPlanSource, counters *repomocks.MockUsageCounterRepository, limits *repomocks.MockPlanFeatureLimitRepository) *accessservices.PolicyService {
	t.Helper()
	costs := repomocks.NewMockActionCreditCostRepository(t)
	costs.EXPECT().List(mock.Anything).Return(defaultCostRows(), nil).Maybe()
	return accessservices.NewPolicyService(subs, counters, limits, costs, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
}

func TestPrincipalBillingStoreFailureIs503(t *testing.T) {
	storeErr := errors.New("connection refused")
	tests := []struct {
		name    string
		repoErr error
		wantErr int
		wantPl  enums.PlanKey
	}{
		{name: "store failure is 503, not a free downgrade", repoErr: storeErr, wantErr: http.StatusServiceUnavailable},
		{name: "not found resolves free", repoErr: gorm.ErrRecordNotFound, wantPl: enums.PlanKeyFree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subs := repomocks.NewMockSubscriptionRepository(t)
			subs.EXPECT().GetActiveByUserID(mock.Anything, "user_1").Return(nil, tt.repoErr).Once()
			svc := accessservices.NewPolicyService(subs, nil, nil, nil, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
			p, _, err := svc.PrincipalWithSubscription(context.Background(), "user_1", false)
			if tt.wantErr != 0 {
				appErr := requireAppError(t, err, tt.wantErr)
				assert.Equal(t, common.CodePolicyUnavailable, appErr.Code)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantPl, p.Plan)
		})
	}
}

func TestPrincipalWithSubscriptionMidCycleUpgrade(t *testing.T) {
	now := time.Now().UTC()
	oldStart := now.AddDate(0, 0, -10)
	futureStart := now.AddDate(0, 0, 20)
	planEnd := futureStart.AddDate(0, 3, 0)
	oldEnd := futureStart
	planSub := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000b", UserID: "user_1", Plan: "3m",
		Status: enums.SubscriptionStatusActive, StartedAt: &futureStart, ExpiresAt: &planEnd,
	}
	coverSub := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000a", UserID: "user_1", Plan: "1m",
		Status: enums.SubscriptionStatusActive, StartedAt: &oldStart, ExpiresAt: &oldEnd,
	}
	normalSub := &models.Subscription{
		ID: "00000000-0000-0000-0000-00000000000c", UserID: "user_1", Plan: "3m",
		Status: enums.SubscriptionStatusActive, StartedAt: &oldStart, ExpiresAt: &planEnd,
	}
	tests := []struct {
		name       string
		planSub    *models.Subscription
		coverSub   *models.Subscription
		coverErr   error
		wantErr    int
		wantPlan   enums.PlanKey
		wantSubID  string
		wantAnchor time.Time
		wantKey    string
	}{
		{
			name:       "future-starting stacked plan keeps the covering plan and cycle",
			planSub:    planSub,
			coverSub:   coverSub,
			wantPlan:   enums.PlanKey1M,
			wantSubID:  coverSub.ID,
			wantAnchor: oldStart,
			wantKey:    "sub:" + coverSub.ID + ":0",
		},
		{
			name:       "active plan sub owns its cycle",
			planSub:    normalSub,
			wantPlan:   enums.PlanKey3M,
			wantSubID:  normalSub.ID,
			wantAnchor: oldStart,
			wantKey:    "sub:" + normalSub.ID + ":0",
		},
		{
			name:       "no covering row falls back to the plan sub",
			planSub:    planSub,
			coverErr:   gorm.ErrRecordNotFound,
			wantPlan:   enums.PlanKey3M,
			wantSubID:  planSub.ID,
			wantAnchor: futureStart,
			wantKey:    "sub:" + planSub.ID + ":0",
		},
		{
			name:     "covering lookup failure fails closed",
			planSub:  planSub,
			coverErr: errors.New("db down"),
			wantErr:  http.StatusServiceUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subs := repomocks.NewMockSubscriptionRepository(t)
			subs.EXPECT().GetActiveByUserID(mock.Anything, "user_1").Return(tt.planSub, nil).Once()
			if tt.planSub.StartedAt != nil && tt.planSub.StartedAt.After(time.Now().UTC()) {
				subs.EXPECT().GetCoveringByUserID(mock.Anything, "user_1", mock.Anything).
					Return(tt.coverSub, tt.coverErr).Once()
			}
			svc := accessservices.NewPolicyService(subs, nil, nil, nil, config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
			p, sub, err := svc.PrincipalWithSubscription(context.Background(), "user_1", false)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantSubID, sub.ID, "the covering subscription is returned for plan-window views")
			assert.Equal(t, tt.wantPlan, p.Plan)
			assert.Equal(t, tt.wantSubID, p.SubID)
			assert.True(t, p.CycleAnchor.Equal(tt.wantAnchor), "anchor %v want %v", p.CycleAnchor, tt.wantAnchor)
			assert.Equal(t, tt.wantKey, svc.PeriodKeyFor(p, enums.UsagePeriodMonth, now))
		})
	}
}

func TestDecideBillingStoreFailureIs503(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		wantErr int
		wantPl  enums.PlanKey
	}{
		{name: "store failure fails 503, never a 429 under the free cap", repoErr: errors.New("connection refused"), wantErr: http.StatusServiceUnavailable},
		{name: "not found evaluates under the free cap", repoErr: gorm.ErrRecordNotFound, wantPl: enums.PlanKeyFree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subs := repomocks.NewMockSubscriptionRepository(t)
			subs.EXPECT().GetActiveByUserID(mock.Anything, "user_1").Return(nil, tt.repoErr).Once()
			counters := repomocks.NewMockUsageCounterRepository(t)
			counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{}, nil).Maybe()
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Maybe()
			svc := newPolicy(t, subs, counters, limits)
			d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
			if tt.wantErr != 0 {
				appErr := requireAppError(t, err, tt.wantErr)
				assert.Equal(t, common.CodePolicyUnavailable, appErr.Code, "a billing-store outage never degrades to a 429 under the free cap")
				return
			}
			require.NoError(t, err)
			require.True(t, d.Allow)
			assert.Equal(t, tt.wantPl, d.Plan)
		})
	}
}

func TestPrincipalResolutionPlanOrder(t *testing.T) {
	tests := []struct {
		name     string
		sub      *models.Subscription
		subErr   error
		wantPlan enums.PlanKey
	}{
		{name: "paid subscription resolves to its plan", sub: paidSub(enums.SubscriptionPlanOneMonth), wantPlan: enums.PlanKey1M},
		{name: "no subscription is free", wantPlan: enums.PlanKeyFree},
		{name: "record not found is free", subErr: gorm.ErrRecordNotFound, wantPlan: enums.PlanKeyFree},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			svc := newPolicy(t, fakeSubscriptions{sub: tt.sub, err: tt.subErr}, counters, limits)
			p, err := svc.Principal(context.Background(), "user_1", false)
			require.NoError(t, err)
			assert.Equal(t, tt.wantPlan, p.Plan)
		})
	}
}

func TestDecideServesSnapshotAndFailsClosed(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodMonth},
	}, nil).Once()

	counters := repomocks.NewMockUsageCounterRepository(t)
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{}, nil).Once()
	svc := newPolicy(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
		counters, limits)

	d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
	require.NoError(t, err)
	require.True(t, d.Allow)
	assert.Equal(t, enums.PlanKey1M, d.Plan)
}

func TestDecidePolicyStoreUnavailable(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	// Decide resolves limits before reading counters; the catalog read must
	// be stubbed so the counters outage is what fails the decision.
	limits.EXPECT().ListAll(mock.Anything).Return(nil, gorm.ErrInvalidDB).Maybe()
	counters := repomocks.NewMockUsageCounterRepository(t)
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return(nil, gorm.ErrInvalidDB).Once()
	svc := newPolicy(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
		counters, limits)

	_, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status, "paid AI fails closed when usage is unreadable (spec §12)")
	require.Equal(t, common.CodePolicyUnavailable, appErr.Code)

	// Completion-critical AI never consults the store: the same outage must
	// still allow a writing score.
	d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionWritingScore)
	require.NoError(t, err)
	assert.True(t, d.Allow)
}

func TestCatalogSnapshotDrivesCharges(t *testing.T) {
	ctx := context.Background()
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	costs := repomocks.NewMockActionCreditCostRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)

	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
	costs.EXPECT().List(mock.Anything).Return([]*models.ActionCreditCost{
		{Action: enums.AccessActionFreeTalkStart, Credits: 3},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 0},
		{Action: enums.AccessActionStudyPlan, Credits: 5},
	}, nil).Once()

	svc := accessservices.NewPolicyService(fakeSubscriptions{}, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	require.NoError(t, svc.SnapshotCatalog(ctx))

	assert.Equal(t, []accessservices.Charge{
		{Counter: enums.CounterKindAICredit, Amount: 3},
	}, svc.Charges(accessservices.ActionFreeTalkStart))
	assert.Equal(t, []accessservices.Charge{
		{Counter: enums.CounterKindAICredit, Amount: 1},
	}, svc.Charges(accessservices.ActionScenarioStart), "scenario start charges the configured credits")
	assert.Empty(t, svc.Charges(accessservices.ActionExamReview), "zero credits = free for an exam review")
	assert.Equal(t, 5, svc.CreditCost(accessservices.ActionStudyPlan))
	assert.Equal(t, []accessservices.CostEntry{
		{Action: accessservices.ActionFreeTalkStart, Credits: 3},
		{Action: accessservices.ActionScenarioStart, Credits: 1},
		{Action: accessservices.ActionExamReview, Credits: 0},
		{Action: accessservices.ActionStudyPlan, Credits: 5},
	}, svc.ActionCosts())
}

func TestDecideZeroCostSkipsUsageReads(t *testing.T) {
	ctx := context.Background()
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	costs := repomocks.NewMockActionCreditCostRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)
	subs := fakeSubscriptions{}

	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
	costs.EXPECT().List(mock.Anything).Return([]*models.ActionCreditCost{
		{Action: enums.AccessActionExamReview, Credits: 0},
		{Action: enums.AccessActionFreeTalkStart, Credits: 1},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionStudyPlan, Credits: 2},
	}, nil).Once()

	svc := accessservices.NewPolicyService(subs, counters, limits, costs,
		config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
	require.NoError(t, svc.SnapshotCatalog(ctx))
	d, err := svc.Decide(ctx, "user_1", false, accessservices.ActionExamReview)
	require.NoError(t, err)
	assert.True(t, d.Allow)
	assert.Empty(t, d.Charges)
	// counters.ListByUser has no expectation: it must not be called.
}

func TestSnapshotFallsBackToDefaults(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(nil, gorm.ErrInvalidDB).Once()
	svc := newPolicy(t, fakeSubscriptions{},
		repomocks.NewMockUsageCounterRepository(t), limits)
	require.NoError(t, svc.SnapshotCatalog(context.Background()), "a catalog outage must never fail the process (spec §5.6)")
	got, err := svc.LimitsForPlan(context.Background(), enums.PlanKeyFree)
	require.NoError(t, err)
	assert.Equal(t, common.DefaultFreeCredits, got[enums.CounterKindAICredit].Value)
}

func TestSnapshotKeepsLastGoodCatalogOnReloadFailure(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 42, Period: enums.UsagePeriodMonth},
	}, nil).Once()
	limits.EXPECT().ListAll(mock.Anything).Return(nil, gorm.ErrInvalidDB).Once()
	svc := newPolicy(t, fakeSubscriptions{},
		repomocks.NewMockUsageCounterRepository(t), limits)
	ctx := context.Background()
	require.NoError(t, svc.SnapshotCatalog(ctx))
	require.NoError(t, svc.SnapshotCatalog(ctx), "a failed reload must not fail the process")
	got, err := svc.LimitsForPlan(ctx, enums.PlanKeyFree)
	require.NoError(t, err)
	assert.Equal(t, 42, got[enums.CounterKindAICredit].Value, "the last-good catalog survives a reload failure")
}

func TestSnapshotWarnsOnMissingRowsAndFallsSoft(t *testing.T) {
	tests := []struct {
		name        string
		costs       []*models.ActionCreditCost
		wantMissing string
		checkAction accessservices.Action
		wantCost    int
	}{
		{name: "missing study plan cost warns", costs: []*models.ActionCreditCost{
			{Action: enums.AccessActionFreeTalkStart, Credits: 3},
			{Action: enums.AccessActionExamReview, Credits: 0},
		}, wantMissing: "study_plan", checkAction: accessservices.ActionStudyPlan, wantCost: 2},
		{name: "missing voice start cost warns", costs: []*models.ActionCreditCost{
			{Action: enums.AccessActionExamReview, Credits: 0},
			{Action: enums.AccessActionStudyPlan, Credits: 5},
		}, wantMissing: "free_talk_start", checkAction: accessservices.ActionFreeTalkStart, wantCost: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(logger.NewWithWriter(&buf, "warn", "json"))
			t.Cleanup(func() { slog.SetDefault(prev) })

			ctx := context.Background()
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			costs := repomocks.NewMockActionCreditCostRepository(t)

			limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Once()
			// One cost row is absent: the snapshot must warn and fall back
			// to the default instead of silently serving it.
			costs.EXPECT().List(mock.Anything).Return(tt.costs, nil).Once()

			svc := accessservices.NewPolicyService(fakeSubscriptions{},
				repomocks.NewMockUsageCounterRepository(t),
				limits, costs,
				config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
			require.NoError(t, svc.SnapshotCatalog(ctx), "a missing row must never fail the snapshot")

			out := buf.String()
			require.Contains(t, out, "action credit cost missing; using fallback")
			require.Contains(t, out, tt.wantMissing, "the warning names the absent action")
			assert.Equal(t, tt.wantCost, svc.CreditCost(tt.checkAction), "missing cost row falls back to the default")
		})
	}
}

func TestDecideAdminBypassesUsageStore(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKeyAdmin, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 1, Period: enums.UsagePeriodMonth},
	}, nil).Once()
	counters := repomocks.NewMockUsageCounterRepository(t)
	svc := newPolicy(t, fakeSubscriptions{},
		counters, limits)

	d, err := svc.Decide(context.Background(), "user_1", true, accessservices.ActionFreeTalkStart)
	require.NoError(t, err)
	require.True(t, d.Allow)
	assert.Equal(t, "admin_bypass", d.Code)
	assert.True(t, counters.AssertNotCalled(t, "ListByUser", mock.Anything, "user_1"),
		"admin decisions never read the usage store")
}

func TestDecideDayPeriodFiltering(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 1, Period: enums.UsagePeriodDay},
	}, nil).Once()
	counters := repomocks.NewMockUsageCounterRepository(t)
	svc := newPolicy(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
		counters, limits)
	dayKey := svc.PeriodKey(enums.UsagePeriodDay, time.Now().UTC())
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: dayKey, Used: 1, Reserved: 0},
	}, nil).Once()

	d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
	require.NoError(t, err)
	require.False(t, d.Allow, "a day-keyed row at the day limit must deny")
	assert.Equal(t, common.CodeInsufficientCredits, d.Code)
}

func TestDecideIgnoresUsageForCountersAbsentFromLimits(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return([]*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodMonth},
	}, nil).Once()
	counters := repomocks.NewMockUsageCounterRepository(t)
	svc := newPolicy(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
		counters, limits)
	monthKey := svc.PeriodKey(enums.UsagePeriodMonth, time.Now().UTC())
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKind("legacy_voice"), PeriodKey: monthKey, Used: 9999, Reserved: 0},
	}, nil).Once()

	d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
	require.NoError(t, err)
	assert.True(t, d.Allow, "a usage row for a counter absent from the plan snapshot must not influence the decision")
}

func TestPeriodKeysCutInConfiguredTimezone(t *testing.T) {
	svc := newPolicy(t, fakeSubscriptions{},
		repomocks.NewMockUsageCounterRepository(t),
		repomocks.NewMockPlanFeatureLimitRepository(t))
	// 2026-11-26 23:30 UTC is already 2026-11-27 in Ho_Chi_Minh (+07).
	now := time.Date(2026, 11, 26, 23, 30, 0, 0, time.UTC)
	assert.Equal(t, "2026-11", svc.PeriodKey(enums.UsagePeriodMonth, now))
	assert.Equal(t, "2026-11-27", svc.PeriodKey(enums.UsagePeriodDay, now), "the day key follows APP_TIMEZONE, not UTC")
	assert.Equal(t, "all", svc.PeriodKey(enums.UsagePeriodTotal, now))

	reset := svc.ResetAt(enums.UsagePeriodMonth, now)
	assert.Equal(t, "2026-12-01 00:00:00 +0700 +0700", reset.Format("2006-01-02 15:04:05 -0700 Z0700"))
}

func TestAppErrorMapsDenials(t *testing.T) {
	deny := func(code string) accessservices.Decision {
		return accessservices.Decision{
			Allow: false, Code: code, Plan: enums.PlanKeyFree,
			Charges:         []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
			LimitingCounter: enums.CounterKindAICredit, Limit: 15, Used: 15, Remaining: 0,
			RequiredPlan: enums.PlanKey1M,
		}
	}
	tests := []struct {
		name       string
		decision   accessservices.Decision
		wantStatus int
		wantCode   string
	}{
		{name: "allow maps to nil", decision: accessservices.Decision{Allow: true}},
		{name: "insufficient credits is 429", decision: deny(common.CodeInsufficientCredits), wantStatus: 429, wantCode: common.CodeInsufficientCredits},
		{name: "feature not in plan is 403", decision: deny(common.CodeFeatureNotInPlan), wantStatus: 403, wantCode: common.CodeFeatureNotInPlan},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := accessservices.AppError(tt.decision)
			if tt.wantCode == "" {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.wantStatus, got.Status)
			assert.Equal(t, tt.wantCode, got.Code)
			details, ok := got.Details.(map[string]any)
			require.True(t, ok, "denials carry a Details payload")
			for _, key := range []string{"code", "feature", "required", "limit", "used", "remaining", "resetAt", "requiredPlan", "upgradeUrl"} {
				assert.Contains(t, details, key)
			}
			assert.Equal(t, tt.wantCode, details["code"])
			assert.Equal(t, 1, details["required"], "the limiting charge amount is reported")
		})
	}
}

// Decide stamps the limiting counter's reset instant: rolling periods get
// the next boundary in APP_TIMEZONE, total periods get nil (the UI shows
// "no reset"). The denial wire detail mirrors it RFC3339-or-nil.
func TestDecideResetAtFollowsLimitingPeriod(t *testing.T) {
	newSvc := func(t *testing.T, limits []*models.PlanFeatureLimit, counters []*models.UsageCounter) *accessservices.PolicyService {
		t.Helper()
		limitsRepo := repomocks.NewMockPlanFeatureLimitRepository(t)
		limitsRepo.EXPECT().ListAll(mock.Anything).Return(limits, nil).Once()
		countersRepo := repomocks.NewMockUsageCounterRepository(t)
		countersRepo.EXPECT().ListByUser(mock.Anything, "user_1").Return(counters, nil).Once()
		return newPolicy(t, fakeSubscriptions{sub: paidSub(enums.SubscriptionPlanOneMonth)},
			countersRepo, limitsRepo)
	}
	tests := []struct {
		name       string
		limits     []*models.PlanFeatureLimit
		counters   []*models.UsageCounter
		wantReset  bool
		wantDetail any
	}{
		{
			name: "month denial carries the next reset",
			limits: []*models.PlanFeatureLimit{
				{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 1, Period: enums.UsagePeriodMonth},
			},
			counters: []*models.UsageCounter{
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: currentMonthKey(), Used: 1},
			},
			wantReset: true,
		},
		{
			name: "total denial never resets",
			limits: []*models.PlanFeatureLimit{
				{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 1, Period: enums.UsagePeriodTotal},
			},
			counters: []*models.UsageCounter{
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "all", Used: 1},
			},
			wantReset: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newSvc(t, tt.limits, tt.counters)
			d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
			require.NoError(t, err)
			require.False(t, d.Allow)
			if tt.wantReset {
				require.NotNil(t, d.ResetAt, "a month-limit denial names its reset")
			} else {
				require.Nil(t, d.ResetAt, "a total-limit denial never resets")
			}
			wire := accessservices.AppError(d)
			require.NotNil(t, wire)
			details, ok := wire.Details.(map[string]any)
			require.True(t, ok)
			assert.Contains(t, details, "required")
			assert.Contains(t, details, "remaining")
			if tt.wantReset {
				resetAt, ok := details["resetAt"].(string)
				require.True(t, ok, "a month-limit denial renders resetAt RFC3339")
				parsed, perr := time.Parse(time.RFC3339, resetAt)
				require.NoError(t, perr)
				assert.Equal(t, d.ResetAt.Format(time.RFC3339), parsed.Format(time.RFC3339))
			} else {
				assert.Nil(t, details["resetAt"], "a total-limit denial renders a null resetAt")
			}
		})
	}
}

// TestDecideFiltersSubscriptionCycleKeys pins the F2 cycle filter: a paid
// principal's usage rows match by subscription-cycle key, so a cycle row at
// limit-1 denies (amount 5) while a calendar row alone allows. The denial
// resetAt is the cycle boundary, not the calendar 1st.
func TestDecideFiltersSubscriptionCycleKeys(t *testing.T) {
	anchor := periodAt("2026-12-15 00:00")
	sub := &models.Subscription{
		ID: "sub-1", Plan: enums.SubscriptionPlanOneMonth,
		Status: enums.SubscriptionStatusActive, StartedAt: &anchor,
	}
	limits := []*models.PlanFeatureLimit{
		{PlanKey: enums.PlanKey1M, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 100, Period: enums.UsagePeriodMonth},
	}
	costs := []*models.ActionCreditCost{
		{Action: enums.AccessActionExamReview, Credits: 5},
	}
	newSvc := func(t *testing.T, rows []*models.UsageCounter) *accessservices.PolicyService {
		t.Helper()
		limitsRepo := repomocks.NewMockPlanFeatureLimitRepository(t)
		limitsRepo.EXPECT().ListAll(mock.Anything).Return(limits, nil).Once()
		costsRepo := repomocks.NewMockActionCreditCostRepository(t)
		costsRepo.EXPECT().List(mock.Anything).Return(costs, nil).Once()
		counters := repomocks.NewMockUsageCounterRepository(t)
		counters.EXPECT().ListByUser(mock.Anything, "user_1").Return(rows, nil).Once()
		svc := accessservices.NewPolicyService(fakeSubscriptions{sub: sub}, counters, limitsRepo, costsRepo,
			config.AccessConfig{Timezone: "Asia/Ho_Chi_Minh"})
		// Warm the snapshot: Decide reads charges before its own refresh, so
		// a cold service would evaluate the default cost (1), not the
		// catalog cost (5). Wiring pre-loads before serving; tests do it here.
		require.NoError(t, svc.SnapshotCatalog(context.Background()))
		return svc
	}

	now := time.Now().UTC()
	paid := accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M, SubID: "sub-1", CycleAnchor: anchor}
	cycleKey := accessservices.CycleKeyForTests(paid, enums.UsagePeriodMonth, now, periodLoc)
	calendarKey := now.In(periodLoc).Format("2006-01")
	_, _, wantReset := accessservices.CycleBounds(anchor, now, periodLoc)

	tests := []struct {
		name      string
		rows      []*models.UsageCounter
		wantAllow bool
	}{
		{
			name: "cycle row at limit-1 denies",
			rows: []*models.UsageCounter{
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: cycleKey, Used: 99},
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: calendarKey, Used: 99},
			},
		},
		{
			name: "calendar row alone allows",
			rows: []*models.UsageCounter{
				{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: calendarKey, Used: 99},
			},
			wantAllow: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newSvc(t, tt.rows)
			d, err := svc.Decide(context.Background(), "user_1", false, accessservices.ActionExamReview)
			require.NoError(t, err)
			if tt.wantAllow {
				require.True(t, d.Allow, "a calendar row must not count against a cycled principal")
				return
			}
			require.False(t, d.Allow, "the cycle row at limit-1 with amount 5 must deny")
			assert.Equal(t, common.CodeInsufficientCredits, d.Code)
			assert.Equal(t, 100, d.Limit)
			assert.Equal(t, 99, d.Used)
			require.NotNil(t, d.ResetAt, "a month-limit denial names its reset")
			assert.True(t, d.ResetAt.Equal(wantReset),
				"resetAt follows the cycle boundary %v, got %v", wantReset, d.ResetAt)
		})
	}
}

// TestCurrentPeriodKeyCutsCycleKey pins the grant-targeting seam: a paid
// principal with an active subscription resolves its subscription-cycle key
// (sub:<id>:0 for a fresh anchor), never the calendar month.
func TestCurrentPeriodKeyCutsCycleKey(t *testing.T) {
	anchor := time.Now().UTC()
	sub := &models.Subscription{
		ID: "sub-7", Plan: enums.SubscriptionPlanOneMonth,
		Status: enums.SubscriptionStatusActive, StartedAt: &anchor,
	}
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().ListAll(mock.Anything).Return(usageCatalog(), nil).Maybe()
	svc := newPolicy(t, fakeSubscriptions{sub: sub},
		repomocks.NewMockUsageCounterRepository(t), limits)

	key, err := svc.CurrentPeriodKey(context.Background(), "user_1")
	require.NoError(t, err)
	require.Equal(t, "sub:sub-7:0", key, "a fresh anchor sits in cycle 0")
}
