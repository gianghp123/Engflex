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
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/payments/dtos/requests"
	"engflex-api/internal/modules/payments/services"
)

func TestSubscriptionService_GetActive(t *testing.T) {
	t.Run("returns the active subscription", func(t *testing.T) {
		svc, mockRepo, _ := setupSubscription(t)
		expires := time.Now().Add(24 * time.Hour)
		mockRepo.On("GetActiveByUserID", mock.Anything, "user_1").
			Return(&models.Subscription{ID: "sub_1", UserID: "user_1", Status: enums.SubscriptionStatusActive, ExpiresAt: &expires}, nil)

		sub, err := svc.GetActive(context.Background(), "user_1")

		require.NoError(t, err)
		require.NotNil(t, sub)
		assert.Equal(t, "sub_1", sub.ID)
	})

	t.Run("no active subscription returns nil, not an error", func(t *testing.T) {
		svc, mockRepo, _ := setupSubscription(t)
		mockRepo.On("GetActiveByUserID", mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound)

		sub, err := svc.GetActive(context.Background(), "user_1")

		require.NoError(t, err)
		assert.Nil(t, sub)
	})
}

func TestSubscriptionService_Grant(t *testing.T) {
	svc, mockRepo, mockPlans := setupSubscription(t)
	mockPlans.On("GetByPlan", mock.Anything, enums.SubscriptionPlanOneMonth).
		Return(&models.Plan{Plan: enums.SubscriptionPlanOneMonth, Months: 1, Amount: 99_000, Currency: "VND", IsActive: true}, nil)
	mockRepo.On("LockUser", mock.Anything, "user_1").Return(nil)
	mockRepo.On("GetActiveByUserID", mock.Anything, "user_1").Return(nil, gorm.ErrRecordNotFound)
	mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Subscription) bool {
		return m.UserID == "user_1" &&
			m.Plan == enums.SubscriptionPlanOneMonth &&
			m.Status == enums.SubscriptionStatusActive &&
			m.StartedAt != nil &&
			m.ExpiresAt != nil &&
			m.ExpiresAt.After(*m.StartedAt) &&
			m.Amount > 0
	})).Return(nil)

	res, err := svc.Grant(context.Background(), "user_1", requests.GrantSubscription{Plan: enums.SubscriptionPlanOneMonth})

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, enums.SubscriptionStatusActive, res.Status)
}

func TestSubscriptionService_GrantAnchorsToActiveExpiry(t *testing.T) {
	activeEnd := time.Now().AddDate(0, 0, 20)
	svc, mockRepo, mockPlans := setupSubscription(t)
	mockPlans.On("GetByPlan", mock.Anything, enums.SubscriptionPlanOneMonth).
		Return(&models.Plan{Plan: enums.SubscriptionPlanOneMonth, Months: 1, Amount: 99_000, Currency: "VND", IsActive: true}, nil)
	mockRepo.On("LockUser", mock.Anything, "user_1").Return(nil)
	mockRepo.On("GetActiveByUserID", mock.Anything, "user_1").
		Return(&models.Subscription{ID: "sub_live", UserID: "user_1", Status: enums.SubscriptionStatusActive, ExpiresAt: &activeEnd}, nil)
	mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Subscription) bool {
		return m.StartedAt != nil && m.StartedAt.Equal(activeEnd) &&
			m.ExpiresAt != nil && m.ExpiresAt.Equal(activeEnd.AddDate(0, 1, 0))
	})).Return(nil)

	res, err := svc.Grant(context.Background(), "user_1", requests.GrantSubscription{Plan: enums.SubscriptionPlanOneMonth})

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, res.StartedAt.Equal(activeEnd))
	assert.True(t, res.ExpiresAt.Equal(activeEnd.AddDate(0, 1, 0)))
}

func TestSubscriptionService_Grant_UnknownPlan(t *testing.T) {
	svc, mockRepo, mockPlans := setupSubscription(t)
	mockPlans.On("GetByPlan", mock.Anything, enums.SubscriptionPlan("bogus")).
		Return(nil, gorm.ErrRecordNotFound)

	_, err := svc.Grant(context.Background(), "user_1", requests.GrantSubscription{Plan: enums.SubscriptionPlan("bogus")})

	requireAppError(t, err, http.StatusBadRequest)
	mockRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestRevokeCancelsAllActiveRows(t *testing.T) {
	tests := []struct {
		name      string
		affected  int64
		repoErr   error
		wantErr   int
		wantCalls bool
	}{
		{name: "active rows cancelled", affected: 2, wantCalls: true},
		{name: "nothing active is a no-op", affected: 0},
		{name: "store failure is 500", repoErr: errors.New("db down"), wantErr: 500, wantCalls: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockSubscriptionRepository(t)
			if tt.wantCalls {
				repo.EXPECT().CancelAllActive(mock.Anything, "user_1").Return(tt.affected, tt.repoErr).Once()
			} else {
				repo.EXPECT().CancelAllActive(mock.Anything, "user_1").Return(int64(0), nil).Once()
			}
			plans := repomocks.NewMockPlanRepository(t)
			svc := services.NewSubscriptionService(repo, plans, fakeTxManager{}, nil)
			err := svc.Revoke(context.Background(), "user_1")
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestSubscriptionService_ListAll(t *testing.T) {
	svc, mockRepo, _ := setupSubscription(t)
	mockRepo.On("ListAll", mock.Anything, enums.SubscriptionStatus(""), enums.SubscriptionPlan(""), "user_1", 20, 0).
		Return([]*models.Subscription{{ID: "sub_1", UserID: "user_1"}}, nil)
	mockRepo.On("CountAll", mock.Anything, enums.SubscriptionStatus(""), enums.SubscriptionPlan(""), "user_1").
		Return(int64(1), nil)

	items, total, err := svc.ListAll(context.Background(), "", "", " user_1 ", 20, 0)

	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, items, 1)
}
