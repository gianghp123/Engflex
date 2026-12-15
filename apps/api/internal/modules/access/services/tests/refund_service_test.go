// RefundService (faults F4/F5/F9): every return is one ledger row + one
// clamped current-period counter decrement in a single transaction.
// Nothing committed, or no current-period usage, is an honest no-op — the
// charge is never reversed without the credit being usable.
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

func committedEvent(amount int) *models.UsageEvent {
	return &models.UsageEvent{UserID: "user_1", CounterKey: enums.CounterKindAICredit,
		PeriodKey: "2026-11", Amount: amount, Status: enums.UsageEventStatusCommitted}
}

func TestRefundServiceConversationSources(t *testing.T) {
	convInput := func(source enums.CreditRefundSource) accessservices.RefundInput {
		return accessservices.RefundInput{Actor: "admin_1", UserID: "user_1", Source: source,
			LedgerRef: "conv-1", ConversationID: "conv-1", Reason: "bad session"}
	}
	tests := []struct {
		name       string
		source     enums.CreditRefundSource
		committed  []*models.UsageEvent
		refunded   int
		guarded    bool // refunds.CreateGuarded inserted?
		wantRefund int
		wantErrIs  error
	}{
		{name: "report refund returns committed credits",
			source: enums.CreditRefundSourceReport, committed: []*models.UsageEvent{committedEvent(5)},
			refunded: 5, guarded: true, wantRefund: 5},
		{name: "already refunded by the direct path is a no-op",
			source: enums.CreditRefundSourceReport, committed: nil, wantRefund: 0},
		{name: "closed-period usage clamps to current used",
			source: enums.CreditRefundSourceConversation, committed: []*models.UsageEvent{committedEvent(5)},
			refunded: 3, guarded: true, wantRefund: 3},
		{name: "zero current usage never reverses the charge",
			source: enums.CreditRefundSourceEngineLoss, committed: []*models.UsageEvent{committedEvent(5)},
			refunded: 0, wantRefund: 0},
		{name: "duplicate ledger ref conflicts",
			source: enums.CreditRefundSourceConversation, committed: []*models.UsageEvent{committedEvent(5)},
			refunded: 5, guarded: false, wantErrIs: accessservices.ErrRefundAlreadyApplied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refunds := repomocks.NewMockCreditRefundRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			counters := repomocks.NewMockUsageCounterRepository(t)
			events.EXPECT().WithTx(mock.Anything).Return(events).Maybe()
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Maybe()
			refunds.EXPECT().WithTx(mock.Anything).Return(refunds).Maybe()

			keys := []string{"conversation:conv-1:" + string(enums.CounterKindAICredit)}
			events.EXPECT().ListCommittedByKeys(mock.Anything, "user_1", keys).Return(tt.committed, nil).Once()
			if len(tt.committed) > 0 {
				counters.EXPECT().RefundUpTo(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-12", 5).
					Return(tt.refunded, nil).Once()
			}
			if tt.guarded {
				events.EXPECT().RefundCommitted(mock.Anything, "user_1", keys).Return(tt.committed, nil).Once()
				refunds.EXPECT().CreateGuarded(mock.Anything, mock.MatchedBy(func(m *models.CreditRefund) bool {
					return m.Source == tt.source && m.LedgerRef == "conv-1" &&
						m.Amount == tt.wantRefund && m.Requested == 5
				})).Return(true, nil).Once()
			} else if tt.wantErrIs != nil {
				events.EXPECT().RefundCommitted(mock.Anything, "user_1", keys).Return(tt.committed, nil).Once()
				refunds.EXPECT().CreateGuarded(mock.Anything, mock.Anything).Return(false, nil).Once()
			}

			svc := accessservices.NewRefundService(refunds, events, counters, fakeTxManager{}, stubPeriodResolver{key: "2026-12"})
			got, err := svc.Refund(context.Background(), convInput(tt.source))
			if tt.wantErrIs != nil {
				// The sentinel maps to a 409 already_refunded AppError for
				// the wire; errors.Is cannot cross that mapping (AppError
				// causes attach only via FromDBError), so the conflict is
				// asserted by status + code here.
				appErr := requireAppError(t, err, 409)
				assert.Equal(t, "already_refunded", appErr.Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantRefund, got)
		})
	}
}

func TestRefundServiceUserCredit(t *testing.T) {
	refunds := repomocks.NewMockCreditRefundRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Maybe()
	refunds.EXPECT().WithTx(mock.Anything).Return(refunds).Maybe()

	// No event interaction: the user-credit path never touches the ledger.
	counters.EXPECT().RefundUpTo(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-12", 4).
		Return(4, nil).Once()
	refunds.EXPECT().CreateGuarded(mock.Anything, mock.MatchedBy(func(m *models.CreditRefund) bool {
		return m.Source == enums.CreditRefundSourceUserCredit && m.LedgerRef == "refund-42" && m.Amount == 4
	})).Return(true, nil).Once()

	svc := accessservices.NewRefundService(refunds, events, counters, fakeTxManager{}, stubPeriodResolver{key: "2026-12"})
	got, err := svc.Refund(context.Background(), accessservices.RefundInput{
		Actor: "admin_1", UserID: "user_1", Source: enums.CreditRefundSourceUserCredit,
		LedgerRef: "refund-42", Reason: "support", Requested: 4,
	})
	require.NoError(t, err)
	assert.Equal(t, 4, got)
}

func TestRefundServiceMapsConflictsAndOutages(t *testing.T) {
	tests := []struct {
		name      string
		periodErr error
		wantErr   int
	}{
		{name: "period resolver failure is 503", periodErr: errors.New("billing down"), wantErr: 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refunds := repomocks.NewMockCreditRefundRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			counters := repomocks.NewMockUsageCounterRepository(t)
			events.EXPECT().WithTx(mock.Anything).Return(events).Maybe()
			keys := []string{"conversation:conv-1:" + string(enums.CounterKindAICredit)}
			events.EXPECT().ListCommittedByKeys(mock.Anything, "user_1", keys).
				Return([]*models.UsageEvent{committedEvent(5)}, nil).Once()
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Maybe()
			// The period failure returns before any counter/ledger write,
			// so these hold only for documentation, never as requirements.
			counters.EXPECT().RefundUpTo(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(5, nil).Maybe()
			events.EXPECT().RefundCommitted(mock.Anything, "user_1", keys).
				Return([]*models.UsageEvent{committedEvent(5)}, nil).Maybe()
			refunds.EXPECT().CreateGuarded(mock.Anything, mock.Anything).Return(true, nil).Maybe()

			svc := accessservices.NewRefundService(refunds, events, counters, fakeTxManager{}, stubPeriodResolver{err: tt.periodErr})
			_, err := svc.Refund(context.Background(), accessservices.RefundInput{
				UserID: "user_1", Source: enums.CreditRefundSourceConversation,
				LedgerRef: "conv-1", ConversationID: "conv-1", Requested: 0,
			})
			requireAppError(t, err, tt.wantErr)
		})
	}
}

// A concurrent refund of the same charge that flips the committed rows
// first must fail closed: the pre-read is stale, RefundCommitted matches
// nothing, and no ledger row is inserted — the conflict rolls the
// transaction back, undoing the counter decrement instead of returning
// the credit twice. No CreateGuarded expectation is set: any ledger
// insert fails the test.
func TestRefundServiceStaleFlipConflicts(t *testing.T) {
	refunds := repomocks.NewMockCreditRefundRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events.EXPECT().WithTx(mock.Anything).Return(events).Maybe()
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Maybe()
	refunds.EXPECT().WithTx(mock.Anything).Return(refunds).Maybe()

	keys := []string{"conversation:conv-1:" + string(enums.CounterKindAICredit)}
	events.EXPECT().ListCommittedByKeys(mock.Anything, "user_1", keys).
		Return([]*models.UsageEvent{committedEvent(5)}, nil).Once()
	counters.EXPECT().RefundUpTo(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-12", 5).
		Return(5, nil).Once()
	// The racing refund flipped the rows first: nothing left to flip.
	events.EXPECT().RefundCommitted(mock.Anything, "user_1", keys).
		Return(nil, nil).Once()

	svc := accessservices.NewRefundService(refunds, events, counters, fakeTxManager{}, stubPeriodResolver{key: "2026-12"})
	_, err := svc.Refund(context.Background(), accessservices.RefundInput{
		Actor: "admin_1", UserID: "user_1", Source: enums.CreditRefundSourceConversation,
		LedgerRef: "conv-1", ConversationID: "conv-1", Reason: "bad session",
	})
	appErr := requireAppError(t, err, 409)
	assert.Equal(t, "already_refunded", appErr.Code)
}
