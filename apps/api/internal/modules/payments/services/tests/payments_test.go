package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/payments/services"
)

// fakeTxManager runs the fn against a nil *gorm.DB; the mock repos ignore
// it, and Grant's tx-scoped path skips WithTx when tx is nil (mirroring
// sepayService.runInTx).
type fakeTxManager struct{}

func (fakeTxManager) Run(ctx context.Context, fn func(tx *gorm.DB) error) error { return fn(nil) }

func setupSubscription(t *testing.T) (services.SubscriptionService, *mocks.MockSubscriptionRepository, *mocks.MockPlanRepository) {
	t.Helper()
	mockRepo := mocks.NewMockSubscriptionRepository(t)
	mockPlans := mocks.NewMockPlanRepository(t)
	mockTxns := mocks.NewMockPaymentTransactionRepository(t)
	svc := services.NewSubscriptionService(mockRepo, mockPlans, fakeTxManager{}, mockTxns)
	return svc, mockRepo, mockPlans
}

func setupPlan(t *testing.T) (services.PlanService, *mocks.MockPlanRepository) {
	t.Helper()
	mockRepo := mocks.NewMockPlanRepository(t)
	svc := services.NewPlanService(mockRepo)
	return svc, mockRepo
}

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}
