// Renewal anchoring (fault F1): a payment while a subscription is live
// extends that subscription; it must never create a row the old one
// shadows until it dies. The pure window is table-tested deterministically;
// the webhook test pins the wiring: UpdateStatus must receive the anchored
// window, exact for the extension case (fixture expiry, not wall clock).
package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/payments/services"
)

func TestRenewalWindow(t *testing.T) {
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	activeEnd := now.AddDate(0, 1, 5) // live sub expires Jan 15
	active := &models.Subscription{ExpiresAt: &activeEnd}
	tests := []struct {
		name   string
		now    time.Time
		active *models.Subscription
		months int
		wantS  time.Time
	}{
		{name: "renewal while live extends from expiry",
			now: now, active: active, months: 1, wantS: activeEnd},
		{name: "expired sub starts now",
			now: now, active: &models.Subscription{ExpiresAt: ptrTime(now.Add(-time.Hour))}, months: 3, wantS: now},
		{name: "no sub starts now", now: now, active: nil, months: 12, wantS: now},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end := services.RenewalWindow(tt.now, tt.active, tt.months)
			require.True(t, tt.wantS.Equal(start), "start %v, want %v", start, tt.wantS)
			require.True(t, end.Equal(start.AddDate(0, tt.months, 0)), "end %v", end)
		})
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestHandleWebhookRenewalAnchorsToActiveExpiry(t *testing.T) {
	subRepo := repomocks.NewMockSubscriptionRepository(t)
	txnRepo := repomocks.NewMockPaymentTransactionRepository(t)
	planRepo := repomocks.NewMockPlanRepository(t)
	subRepo.EXPECT().WithTx(mock.Anything).Return(subRepo).Maybe()
	txnRepo.EXPECT().WithTx(mock.Anything).Return(txnRepo).Maybe()

	activeEnd := time.Now().UTC().AddDate(0, 0, 20) // far future: exact-match fixture
	pending := &models.Subscription{ID: "00000000-0000-0000-0000-0000000000a1", UserID: "user_1", Plan: "1m", Status: enums.SubscriptionStatusPending}
	txn := &models.PaymentTransaction{ID: "00000000-0000-0000-0000-0000000000b1", SubscriptionID: pending.ID, Amount: 99000, Status: enums.PaymentTransactionStatusPending}
	active := &models.Subscription{ID: "00000000-0000-0000-0000-0000000000c1", UserID: "user_1", Plan: "12m", Status: enums.SubscriptionStatusActive, ExpiresAt: &activeEnd}

	txnRepo.EXPECT().FindPendingMatchForUpdate(mock.Anything, mock.Anything, mock.Anything).Return(txn, nil).Once()
	subRepo.EXPECT().GetByID(mock.Anything, txn.SubscriptionID).Return(pending, nil).Once()
	planRepo.EXPECT().GetByPlan(mock.Anything, enums.SubscriptionPlanOneMonth).Return(&models.Plan{Plan: "1m", Months: 1}, nil).Once()
	subRepo.EXPECT().LockUser(mock.Anything, "user_1").Return(nil).Once()
	subRepo.EXPECT().GetActiveByUserID(mock.Anything, "user_1").Return(active, nil).Once()
	txnRepo.EXPECT().UpdateResult(mock.Anything, txn.ID, enums.PaymentTransactionStatusSucceeded, mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	subRepo.EXPECT().UpdateStatus(mock.Anything, txn.SubscriptionID, enums.SubscriptionStatusActive, &activeEnd, ptrTime(activeEnd.AddDate(0, 1, 0))).Return(nil).Once()

	svc := services.NewSepayService(services.SepayConfig{}, nil, subRepo, txnRepo, planRepo)
	err := svc.HandleWebhook(context.Background(), services.SepayWebhook{
		TransferType: "in", ID: 1, TransferAmount: 99000, Content: "DHXXXXXXXX", Code: "DHXXXXXXXX", Description: "DHXXXXXXXX",
	})
	require.NoError(t, err)
}
