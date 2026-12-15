// Admin limits + user usage (spec §5.6, §8.6): batch validation, catalog
// read, user usage read. Binding-tag cases live in the controller table
// (controllers/tests); this file pins the service rules: plan allowlist,
// duplicate counters, empty payload, and error mapping.
package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/access/dtos/requests"
	accessservices "engflex-api/internal/modules/access/services"
)

// stubRefresher is the policy seam: records refresh calls and serves the
// plan/limit/period answers without a real snapshot. Repository mocks stay
// in repositories/mocks; this is a service-local interface, not a repository.
type stubRefresher struct {
	calls     int
	err       error
	plan      enums.PlanKey
	limits    map[enums.CounterKind]accessservices.Limit
	limitsErr error
	periodKey string
}

func (s *stubRefresher) SnapshotCatalog(ctx context.Context) error {
	s.calls++
	return s.err
}

func (s *stubRefresher) Principal(_ context.Context, userID string, _ bool) (accessservices.Principal, error) {
	plan := s.plan
	if plan == "" {
		plan = enums.PlanKeyFree
	}
	return accessservices.Principal{UserID: userID, Plan: plan}, nil
}

func (s *stubRefresher) LimitsForPlan(_ context.Context, _ enums.PlanKey) (map[enums.CounterKind]accessservices.Limit, error) {
	if s.limitsErr != nil {
		return nil, s.limitsErr
	}
	if s.limits != nil {
		return s.limits, nil
	}
	return map[enums.CounterKind]accessservices.Limit{
		enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth},
	}, nil
}

func (s *stubRefresher) PeriodKey(_ enums.UsagePeriod, _ time.Time) string {
	if s.periodKey != "" {
		return s.periodKey
	}
	return "2026-12"
}

func validLimitReq() requests.UpdatePlanLimits {
	return requests.UpdatePlanLimits{Counters: []requests.PlanLimitInput{
		{CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 15, Period: enums.UsagePeriodMonth},
	}}
}

func TestUpdatePlanLimitsValidation(t *testing.T) {
	tests := []struct {
		name    string
		plan    enums.PlanKey
		mutate  func(*requests.UpdatePlanLimits)
		wantErr int // 0 = success
	}{
		{
			name: "valid batch upsert",
			plan: enums.PlanKeyFree,
		},
		{
			name:    "admin plan rejected",
			plan:    enums.PlanKeyAdmin,
			wantErr: 400,
		},
		{
			name:    "unknown plan rejected",
			plan:    enums.PlanKey("mega"),
			wantErr: 400,
		},
		{
			name: "duplicate counter rejected",
			plan: enums.PlanKeyFree,
			mutate: func(r *requests.UpdatePlanLimits) {
				r.Counters = append(r.Counters, r.Counters[0])
			},
			wantErr: 422,
		},
		{
			name: "empty counters rejected",
			plan: enums.PlanKeyFree,
			mutate: func(r *requests.UpdatePlanLimits) {
				r.Counters = nil
			},
			wantErr: 400,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			policy := &stubRefresher{}
			req := validLimitReq()
			if tt.mutate != nil {
				tt.mutate(&req)
			}
			if tt.wantErr == 0 {
				limits.EXPECT().UpsertBatch(mock.Anything, mock.Anything).RunAndReturn(
					func(ctx context.Context, rows []*models.PlanFeatureLimit) error {
						require.Len(t, rows, 1)
						for _, r := range rows {
							assert.Equal(t, tt.plan, r.PlanKey)
							assert.True(t, r.IsEnabled, "is_enabled comes from the request")
						}
						return nil
					}).Once()
			}
			svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, policy)
			err := svc.UpdatePlanLimits(context.Background(), tt.plan, req)
			if tt.wantErr == 0 {
				require.NoError(t, err)
				assert.Equal(t, 1, policy.calls, "a successful edit invalidates the snapshot")
				return
			}
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			assert.Equal(t, tt.wantErr, appErr.Status)
			assert.Equal(t, 0, policy.calls, "a rejected edit never touches the snapshot")
		})
	}
}

func TestUpdatePlanLimitsSnapshotRefreshIsBestEffort(t *testing.T) {
	limits := repomocks.NewMockPlanFeatureLimitRepository(t)
	limits.EXPECT().UpsertBatch(mock.Anything, mock.Anything).Return(nil).Once()
	policy := &stubRefresher{err: errors.New("snapshot store down")}
	svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, policy)
	require.NoError(t, svc.UpdatePlanLimits(context.Background(), enums.PlanKeyFree, validLimitReq()),
		"the write landed; snapshot refresh is best-effort (TTL converges)")
}

func TestListLimits(t *testing.T) {
	tests := []struct {
		name    string
		rows    []*models.PlanFeatureLimit
		listErr error
		wantErr int
	}{
		{
			name: "catalog listed",
			rows: []*models.PlanFeatureLimit{
				{PlanKey: enums.PlanKeyFree, CounterKey: enums.CounterKindAICredit, IsEnabled: true, LimitValue: 15, Period: enums.UsagePeriodMonth},
			},
		},
		{
			name:    "store failure maps to 500",
			listErr: errors.New("db down"),
			wantErr: 500,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			limits.EXPECT().ListAll(mock.Anything).Return(tt.rows, tt.listErr).Once()
			svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, &stubRefresher{})
			got, err := svc.ListLimits(context.Background())
			if tt.wantErr != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErr, appErr.Status)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.rows, got)
		})
	}
}

func TestUserUsageRead(t *testing.T) {
	counters := []*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Used: 4},
	}
	events := []*models.UsageEvent{
		{ID: "00000000-0000-0000-0000-000000000001", UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Amount: 1},
	}
	tests := []struct {
		name       string
		counterErr error
		eventErr   error
		wantErr    int
		wantEvents int
	}{
		{name: "counters plus recent events", wantEvents: 1},
		{name: "counter failure maps to 500", counterErr: errors.New("db down"), wantErr: 500},
		{name: "event failure maps to 500", eventErr: errors.New("db down"), wantErr: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counterRepo := repomocks.NewMockUsageCounterRepository(t)
			eventRepo := repomocks.NewMockUsageEventRepository(t)
			counterRepo.EXPECT().ListByUser(mock.Anything, "user_1").Return(counters, tt.counterErr).Once()
			if tt.counterErr == nil {
				eventRepo.EXPECT().ListByUser(mock.Anything, "user_1", 50).Return(events, tt.eventErr).Once()
			}
			svc := accessservices.NewAdminAccessService(nil, counterRepo, eventRepo, nil, nil, &stubRefresher{})
			got, err := svc.UserUsage(context.Background(), "user_1")
			if tt.wantErr != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErr, appErr.Status)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, counters, got.Counters)
			assert.Len(t, got.Events, tt.wantEvents)
		})
	}
}

func validCostReq() requests.UpdateActionCosts {
	return requests.UpdateActionCosts{Costs: []requests.ActionCostInput{
		{Action: enums.AccessActionFreeTalkStart, Credits: 1},
		{Action: enums.AccessActionScenarioStart, Credits: 1},
		{Action: enums.AccessActionExamReview, Credits: 1},
		{Action: enums.AccessActionStudyPlan, Credits: 2},
	}}
}

func TestUpdateActionCostsValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*requests.UpdateActionCosts)
		wantErr int
	}{
		{name: "valid batch"},
		{name: "free action rejected", wantErr: 422, mutate: func(r *requests.UpdateActionCosts) {
			r.Costs[0].Action = enums.AccessActionWritingScore
		}},
		{name: "duplicate action rejected", wantErr: 422, mutate: func(r *requests.UpdateActionCosts) {
			r.Costs[1].Action = r.Costs[0].Action
		}},
		{name: "missing action rejected", wantErr: 400, mutate: func(r *requests.UpdateActionCosts) {
			r.Costs = r.Costs[:2]
		}},
		{name: "negative credits rejected", wantErr: 400, mutate: func(r *requests.UpdateActionCosts) {
			r.Costs[0].Credits = -1
		}},
		{name: "above-ceiling credits rejected", wantErr: 400, mutate: func(r *requests.UpdateActionCosts) {
			r.Costs[1].Credits = common.MaxPlanLimitValue + 1
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			costs := repomocks.NewMockActionCreditCostRepository(t)
			policy := &stubRefresher{}
			req := validCostReq()
			if tt.mutate != nil {
				tt.mutate(&req)
			}
			if tt.wantErr == 0 {
				costs.EXPECT().UpsertBatch(mock.Anything, mock.Anything).RunAndReturn(
					func(ctx context.Context, rows []*models.ActionCreditCost) error {
						require.Len(t, rows, 4)
						assert.Equal(t, "admin_1", rows[0].UpdatedBy)
						return nil
					}).Once()
			}
			svc := accessservices.NewAdminAccessService(nil, nil, nil, costs, nil, policy)
			err := svc.UpdateActionCosts(context.Background(), "admin_1", req)
			if tt.wantErr == 0 {
				require.NoError(t, err)
				assert.Equal(t, 1, policy.calls)
				return
			}
			appErr := requireAppError(t, err, tt.wantErr)
			assert.NotEmpty(t, appErr.Message)
		})
	}
}

func TestRefundUserCredits(t *testing.T) {
	tests := []struct {
		name       string
		amount     int
		limitsErr  error
		periodKey  string
		refunded   int
		repoErr    error
		expectCall bool
		skipPolicy bool
		wantRefund int
		wantErr    int
	}{
		{name: "refunds requested amount", amount: 5, periodKey: "2026-12", refunded: 5, expectCall: true, wantRefund: 5},
		{name: "returns clamped amount", amount: 10, refunded: 3, expectCall: true, wantRefund: 3},
		{name: "zero usage is a no-op", amount: 5, refunded: 0, expectCall: true, wantRefund: 0},
		{name: "limits failure is 503", amount: 5, limitsErr: errors.New("db down"), wantErr: 503},
		{name: "counter failure is 500", amount: 5, repoErr: errors.New("db down"), expectCall: true, wantErr: 500},
		{name: "zero amount rejected", amount: 0, wantErr: 400},
		{name: "miswired policy is 503", amount: 5, skipPolicy: true, wantErr: 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			policy := &stubRefresher{limitsErr: tt.limitsErr, periodKey: tt.periodKey}
			period := "2026-12"
			if tt.periodKey != "" {
				period = tt.periodKey
			}
			if tt.expectCall {
				counters.EXPECT().RefundUpTo(mock.Anything, "user_1", enums.CounterKindAICredit, period, tt.amount).
					Return(tt.refunded, tt.repoErr).Once()
			}
			var policyArg accessservices.CreditRefundPolicy = policy
			if tt.skipPolicy {
				policyArg = nil
			}
			svc := accessservices.NewAdminAccessService(nil, counters, nil, nil, nil, policyArg)
			got, err := svc.RefundUserCredits(context.Background(), "admin_1", "user_1", requests.RefundUserCredits{
				Amount: tt.amount, Reason: "support",
			})
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantRefund, got)
		})
	}
}
