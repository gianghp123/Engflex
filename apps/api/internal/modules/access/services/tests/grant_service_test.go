// GrantService: every admin Add credits action is one ledger row plus one
// atomic current-period granted increment in a single transaction, idempotent
// on the caller-supplied ledgerRef.
package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
)

type stubPeriodResolver struct {
	key string
	err error
}

func (s stubPeriodResolver) CurrentPeriodKey(context.Context, string) (string, error) {
	return s.key, s.err
}

func TestGrantService(t *testing.T) {
	tests := []struct {
		name       string
		periodErr  error
		created    bool
		counterErr error
		wantAmount int
		wantErr    int
		wantCode   string
		wantIncr   bool
	}{
		{
			name:    "grant writes ledger row and increments counter",
			created: true, wantAmount: 5, wantIncr: true,
		},
		{
			name:    "duplicate ledger ref conflicts without incrementing",
			created: false, wantErr: 409, wantCode: "already_granted",
		},
		{
			name:      "period resolver failure is 503",
			periodErr: errors.New("billing down"), wantErr: 503,
		},
		{
			name:    "counter increment failure maps to 503",
			created: true, counterErr: errors.New("db down"), wantErr: 503, wantIncr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			grants := repomocks.NewMockCreditGrantRepository(t)
			counters := repomocks.NewMockUsageCounterRepository(t)
			grants.EXPECT().WithTx(mock.Anything).Return(grants).Maybe()
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Maybe()

			if tt.periodErr == nil {
				grants.EXPECT().CreateGuarded(mock.Anything, mock.MatchedBy(func(m *models.CreditGrant) bool {
					return m.AdminID == "admin_1" && m.UserID == "user_1" &&
						m.LedgerRef == "grant-42" && m.Amount == 5 &&
						m.PeriodKey == "2026-12" && m.Reason == "support"
				})).Return(tt.created, nil).Once()
			}
			if tt.wantIncr {
				counters.EXPECT().Grant(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-12", 5).
					Return(tt.counterErr).Once()
			}

			svc := accessservices.NewGrantService(grants, counters, fakeTxManager{}, stubPeriodResolver{key: "2026-12", err: tt.periodErr})
			got, err := svc.Grant(context.Background(), accessservices.GrantInput{
				Actor: "admin_1", UserID: "user_1", LedgerRef: "grant-42", Reason: "support", Amount: 5,
			})
			if tt.wantErr != 0 {
				appErr := requireAppError(t, err, tt.wantErr)
				if tt.wantCode != "" {
					assert.Equal(t, tt.wantCode, appErr.Code)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantAmount, got)
		})
	}
}

func TestGrantServiceRequiresPositiveAmountAndRef(t *testing.T) {
	tests := []struct {
		name string
		in   accessservices.GrantInput
	}{
		{name: "empty ledger ref", in: accessservices.GrantInput{UserID: "user_1", Amount: 5}},
		{name: "zero amount", in: accessservices.GrantInput{UserID: "user_1", LedgerRef: "g1", Amount: 0}},
		{name: "negative amount", in: accessservices.GrantInput{UserID: "user_1", LedgerRef: "g1", Amount: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := accessservices.NewGrantService(
				repomocks.NewMockCreditGrantRepository(t),
				repomocks.NewMockUsageCounterRepository(t),
				fakeTxManager{}, stubPeriodResolver{key: "2026-12"})
			_, err := svc.Grant(context.Background(), tt.in)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "policy_unavailable")
		})
	}
}
