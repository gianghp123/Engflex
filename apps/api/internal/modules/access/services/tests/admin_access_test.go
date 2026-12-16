// Admin limits + user usage (spec §5.6, §8.6): batch validation, catalog
// read, user usage read. Binding-tag cases live in the controller table
// (controllers/tests); this file pins the service rules: plan allowlist,
// duplicate counters, empty payload, and error mapping.
package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/access/dtos/requests"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
)

// stubRefresher is the policy seam: records refresh calls without a real
// snapshot. Repository mocks stay in repositories/mocks; this is a
// service-local interface, not a repository.
type stubRefresher struct {
	calls int
	err   error
}

func (s *stubRefresher) SnapshotCatalog(ctx context.Context) error {
	s.calls++
	return s.err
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
			svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, accessmocks.NewMockCreditGranter(t), policy)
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
	svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, accessmocks.NewMockCreditGranter(t), policy)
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
			svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, accessmocks.NewMockCreditGranter(t), &stubRefresher{})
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
			svc := accessservices.NewAdminAccessService(nil, counterRepo, eventRepo, nil, nil, accessmocks.NewMockCreditGranter(t), &stubRefresher{})
			got, err := svc.UserUsage(context.Background(), "user_1")
			if tt.wantErr != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErr, appErr.Status)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Len(t, got.Counters, 1)
			assert.Equal(t, counters[0].CounterKey, got.Counters[0].CounterKey)
			assert.Equal(t, counters[0].PeriodKey, got.Counters[0].PeriodKey)
			assert.Equal(t, counters[0].Used, got.Counters[0].Used)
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
			svc := accessservices.NewAdminAccessService(nil, nil, nil, costs, nil, accessmocks.NewMockCreditGranter(t), policy)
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

func TestGrantUserCreditsDelegatesToGrantService(t *testing.T) {
	tests := []struct {
		name       string
		amount     int
		reason     string
		grantID    string
		granted    int
		grantErr   error
		skipGrants bool
		wantGrant  int
		wantErr    int
	}{
		{name: "delegates and reports granted amount", amount: 5, reason: "support", grantID: "grant-42", granted: 5, wantGrant: 5},
		{name: "zero amount rejected", amount: 0, reason: "support", grantID: "grant-44", wantErr: 400},
		{name: "blank reason rejected", amount: 5, reason: "   ", grantID: "grant-45", wantErr: 400},
		{name: "blank grantId rejected", amount: 5, reason: "support", grantID: "   ", wantErr: 400},
		{name: "already applied is 409", amount: 5, reason: "support", grantID: "grant-42",
			grantErr: common.Conflict("credits were already granted").WithCode("already_granted"), wantErr: 409},
		{name: "miswired grants is 503", amount: 5, reason: "support", grantID: "grant-46", skipGrants: true, wantErr: 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var grants accessservices.CreditGranter
			if !tt.skipGrants {
				m := accessmocks.NewMockCreditGranter(t)
				grants = m
				if tt.wantErr == 0 || tt.grantErr != nil {
					m.EXPECT().Grant(mock.Anything, mock.MatchedBy(func(in accessservices.GrantInput) bool {
						return in.Actor == "admin_1" && in.UserID == "user_1" &&
							in.LedgerRef == tt.grantID && in.Amount == tt.amount &&
							in.Reason == tt.reason
					})).Return(tt.granted, tt.grantErr).Once()
				}
			}
			svc := accessservices.NewAdminAccessService(nil, nil, nil, nil, nil, grants, &stubRefresher{})
			got, err := svc.GrantUserCredits(context.Background(), "admin_1", "user_1", requests.GrantUserCredits{
				Amount: tt.amount, Reason: tt.reason, GrantID: tt.grantID,
			})
			if tt.wantErr != 0 {
				appErr := requireAppError(t, err, tt.wantErr)
				if tt.grantErr != nil {
					assert.Equal(t, "already_granted", appErr.Code)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantGrant, got)
		})
	}
}
