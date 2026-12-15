// Admin PUT binding table (spec §8.6): the same gin binding tags the
// controller enforces, driven through the real controller + service with
// mocked repos. Unknown counters, negative and absurd limits fail in
// binding (400) before any store call; unknown plans fail in the service.
package tests

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/access/controllers"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
)

func TestAdminUpdatePlanLimitsBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		plan string
		body string
		want int
	}{
		{
			name: "valid batch upsert",
			plan: "free",
			body: `{"counters":[{"counterKey":"ai_credit","isEnabled":true,"limitValue":15,"period":"month"}]}`,
			want: http.StatusOK,
		},
		{
			name: "unknown counter key rejected",
			plan: "free",
			body: `{"counters":[{"counterKey":"tokens","limitValue":10,"period":"month"}]}`,
			want: http.StatusBadRequest,
		},
		{
			name: "negative limit rejected",
			plan: "free",
			body: `{"counters":[{"counterKey":"ai_credit","limitValue":-1,"period":"month"}]}`,
			want: http.StatusBadRequest,
		},
		{
			name: "absurd limit rejected",
			plan: "free",
			body: `{"counters":[{"counterKey":"ai_credit","limitValue":` + fmt.Sprint(1000000) + `,"period":"month"}]}`,
			want: http.StatusBadRequest,
		},
		{
			name: "unknown plan rejected",
			plan: "mega",
			body: `{"counters":[{"counterKey":"ai_credit","limitValue":10,"period":"month"}]}`,
			want: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			limits := repomocks.NewMockPlanFeatureLimitRepository(t)
			policy := &stubRefresher{}
			if tt.want == http.StatusOK {
				limits.EXPECT().UpsertBatch(mock.Anything, mock.Anything).Return(nil).Once()
			}
			svc := accessservices.NewAdminAccessService(limits, nil, nil, nil, nil, accessmocks.NewMockCreditRefunder(t), policy)
			ctl := controllers.NewAdminAccessController(svc)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPut, "/admin/premium/limits/"+tt.plan, bytes.NewBufferString(tt.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "planKey", Value: tt.plan}}
			c.Set("userID", "admin_1")

			ctl.UpdatePlanLimits(c)
			assert.Equal(t, tt.want, w.Code)
		})
	}
}

func TestAdminUserUsageEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	counters := []*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Used: 4},
	}
	events := []*models.UsageEvent{
		{ID: "00000000-0000-0000-0000-000000000001", UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Amount: 1},
	}
	counterRepo := repomocks.NewMockUsageCounterRepository(t)
	eventRepo := repomocks.NewMockUsageEventRepository(t)
	counterRepo.EXPECT().ListByUser(mock.Anything, "user_1").Return(counters, nil).Once()
	eventRepo.EXPECT().ListByUser(mock.Anything, "user_1", 50).Return(events, nil).Once()
	svc := accessservices.NewAdminAccessService(nil, counterRepo, eventRepo, nil, nil, accessmocks.NewMockCreditRefunder(t), &stubRefresher{})
	ctl := controllers.NewAdminAccessController(svc)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/admin/users/user_1/usage", nil)
	c.Params = gin.Params{{Key: "id", Value: "user_1"}}

	ctl.UserUsage(c)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "00000000-0000-0000-0000-000000000001")
}

// stubRefresher is the policy seam for controller tests.
type stubRefresher struct {
	calls int
}

func (s *stubRefresher) SnapshotCatalog(ctx context.Context) error { s.calls++; return nil }

func TestAdminUpdateActionCostsBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		body string
		want int
	}{
		{
			name: "valid batch upsert",
			body: `{"costs":[{"action":"free_talk_start","credits":1},{"action":"scenario_start","credits":1},{"action":"exam_ai_review","credits":1},{"action":"study_plan","credits":2}]}`,
			want: http.StatusOK,
		},
		{
			name: "unknown action rejected",
			body: `{"costs":[{"action":"nope","credits":1},{"action":"scenario_start","credits":1},{"action":"exam_ai_review","credits":1},{"action":"study_plan","credits":2}]}`,
			want: http.StatusBadRequest,
		},
		{
			name: "absurd credits rejected",
			body: `{"costs":[{"action":"free_talk_start","credits":` + fmt.Sprint(1000000) + `},{"action":"scenario_start","credits":1},{"action":"exam_ai_review","credits":1},{"action":"study_plan","credits":2}]}`,
			want: http.StatusBadRequest,
		},
		{
			name: "short batch rejected by binding",
			body: `{"costs":[{"action":"free_talk_start","credits":1}]}`,
			want: http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			costs := repomocks.NewMockActionCreditCostRepository(t)
			policy := &stubRefresher{}
			if tt.want == http.StatusOK {
				costs.EXPECT().UpsertBatch(mock.Anything, mock.Anything).Return(nil).Once()
			}
			svc := accessservices.NewAdminAccessService(nil, nil, nil, costs, nil, accessmocks.NewMockCreditRefunder(t), policy)
			ctl := controllers.NewAdminAccessController(svc)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPut, "/admin/premium/action-costs", bytes.NewBufferString(tt.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set("userID", "admin_1")

			ctl.UpdateActionCosts(c)
			assert.Equal(t, tt.want, w.Code)
		})
	}
}

func TestAdminRefundUserCreditsEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name      string
		body      string
		want      int
		refund    int
		refundID  string
		refundErr error
	}{
		{name: "valid refund", body: `{"amount":5,"reason":"support","refundId":"refund-42"}`, want: http.StatusOK, refund: 5, refundID: "refund-42"},
		{name: "honest zero refund", body: `{"amount":5,"reason":"support","refundId":"refund-43"}`, want: http.StatusOK, refund: 0, refundID: "refund-43"},
		{name: "zero amount rejected", body: `{"amount":0,"reason":"support","refundId":"refund-44"}`, want: http.StatusBadRequest},
		{name: "negative amount rejected", body: `{"amount":-1,"reason":"support","refundId":"refund-45"}`, want: http.StatusBadRequest},
		{name: "missing reason rejected", body: `{"amount":5,"refundId":"refund-46"}`, want: http.StatusBadRequest},
		{name: "blank reason rejected", body: `{"amount":5,"reason":"   ","refundId":"refund-47"}`, want: http.StatusBadRequest},
		{name: "missing refundId rejected", body: `{"amount":5,"reason":"support"}`, want: http.StatusBadRequest},
		{name: "absurd amount rejected", body: `{"amount":100001,"reason":"support","refundId":"refund-48"}`, want: http.StatusBadRequest},
		{name: "duplicate refundId is 409", body: `{"amount":5,"reason":"support","refundId":"refund-42"}`, want: http.StatusConflict, refundID: "refund-42",
			refundErr: common.Conflict("this refund was already applied").WithCode("already_refunded")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refunds := accessmocks.NewMockCreditRefunder(t)
			if tt.want == http.StatusOK || tt.refundErr != nil {
				refunds.EXPECT().Refund(mock.Anything, mock.MatchedBy(func(in accessservices.RefundInput) bool {
					return in.Actor == "admin_1" && in.UserID == "user_1" &&
						in.Source == enums.CreditRefundSourceUserCredit && in.LedgerRef == tt.refundID
				})).Return(tt.refund, tt.refundErr).Once()
			}
			svc := accessservices.NewAdminAccessService(nil, nil, nil, nil, nil, refunds, &stubRefresher{})
			ctl := controllers.NewAdminAccessController(svc)

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/admin/users/user_1/credits/refund", bytes.NewBufferString(tt.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "id", Value: "user_1"}}
			c.Set("userID", "admin_1")

			ctl.RefundUserCredits(c)
			require.Equal(t, tt.want, w.Code, w.Body.String())
			if tt.want == http.StatusOK {
				assert.Contains(t, w.Body.String(), fmt.Sprintf(`"refundedCredits":%d`, tt.refund))
			}
			if tt.refundErr != nil {
				assert.Contains(t, w.Body.String(), "already applied")
			}
		})
	}
}
