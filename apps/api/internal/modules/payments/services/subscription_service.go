package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/payments/dtos/requests"
	"engflex-api/internal/modules/payments/dtos/responses"
)

// SubscriptionService answers "what access does this user currently have"
// and owns the admin manual-grant path (no payment, straight to active).
// The payment-driven pending->active/failed transition lives in
// SepayService, which reuses the same repository.
type SubscriptionService interface {
	GetActive(ctx context.Context, userID string) (*responses.Subscription, error)
	ListByUserID(ctx context.Context, userID string, limit, offset int) ([]*responses.Subscription, int64, error)
	Grant(ctx context.Context, userID string, req requests.GrantSubscription) (*responses.Subscription, error)
	// Revoke cancels every active subscription row for the user, if any. A
	// no-op (not an error) when the user has no active subscription — the
	// admin console's "None" plan option always calls this, whether or not
	// there was anything to revoke.
	Revoke(ctx context.Context, userID string) error
	// ListAll backs the admin-wide subscriptions view (every user).
	// status/plan filter when non-empty.
	ListAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string, limit, offset int) ([]*responses.Subscription, int64, error)
	// ListTransactionsBySubscriptionID is the admin payment-attempt audit
	// trail for one subscription (the user subscription detail page).
	ListTransactionsBySubscriptionID(ctx context.Context, subscriptionID string) ([]*responses.PaymentTransaction, error)
}

type subscriptionService struct {
	repo         repositories.SubscriptionRepository
	plans        repositories.PlanRepository
	tx           repositories.TransactionManager
	transactions repositories.PaymentTransactionRepository
}

// NewSubscriptionService builds the service over the repository interfaces.
func NewSubscriptionService(repo repositories.SubscriptionRepository, plans repositories.PlanRepository, tx repositories.TransactionManager, transactions repositories.PaymentTransactionRepository) SubscriptionService {
	return &subscriptionService{repo: repo, plans: plans, tx: tx, transactions: transactions}
}

func toPaymentTransactionResponse(m *models.PaymentTransaction) *responses.PaymentTransaction {
	return &responses.PaymentTransaction{
		ID:             m.ID,
		SubscriptionID: m.SubscriptionID,
		Provider:       m.Provider,
		ProviderTxnRef: m.ProviderTxnRef,
		ProviderTxnNo:  m.ProviderTxnNo,
		Amount:         m.Amount,
		Status:         m.Status,
		ResponseCode:   m.ResponseCode,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}

func toSubscriptionResponse(m *models.Subscription) *responses.Subscription {
	return &responses.Subscription{
		ID:        m.ID,
		UserID:    m.UserID,
		Plan:      m.Plan,
		Status:    m.Status,
		Amount:    m.Amount,
		Currency:  m.Currency,
		StartedAt: m.StartedAt,
		ExpiresAt: m.ExpiresAt,
		Note:      m.Note,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// GetActive returns the user's current active subscription, or nil (not an
// error) when they have none.
func (s *subscriptionService) GetActive(ctx context.Context, userID string) (*responses.Subscription, error) {
	m, err := s.repo.GetActiveByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "get active subscription failed", appErr, "user_id", userID)
		return nil, appErr
	}
	return toSubscriptionResponse(m), nil
}

func (s *subscriptionService) ListByUserID(ctx context.Context, userID string, limit, offset int) ([]*responses.Subscription, int64, error) {
	items, err := s.repo.ListByUserID(ctx, userID, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "list subscriptions failed", appErr, "user_id", userID)
		return nil, 0, appErr
	}
	total, err := s.repo.CountByUserID(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "count subscriptions failed", appErr, "user_id", userID)
		return nil, 0, appErr
	}
	out := make([]*responses.Subscription, 0, len(items))
	for _, m := range items {
		out = append(out, toSubscriptionResponse(m))
	}
	return out, total, nil
}

// Grant is the admin manual path: created directly as active, no payment
// attempt and no payment_transactions row. Pulls the current price from
// the plans table — a price edited after this grant never changes what
// this subscription already recorded.
func (s *subscriptionService) Grant(ctx context.Context, userID string, req requests.GrantSubscription) (*responses.Subscription, error) {
	def, err := s.plans.GetByPlan(ctx, req.Plan)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.BadRequest("unknown plan")
		}
		appErr := common.FromDBError(err, "plan")
		logger.Report(ctx, "load plan for grant failed", appErr, "plan", req.Plan)
		return nil, appErr
	}
	var m *models.Subscription
	runErr := s.tx.Run(ctx, func(tx *gorm.DB) error {
		r := s.repo
		if tx != nil {
			r = s.repo.WithTx(tx)
		}
		// Serialize concurrent activations for this user inside the tx:
		// webhook racing Grant (or two Grants) must read each other's
		// expiry instead of both extending from the same base (fault F1).
		if err := r.LockUser(ctx, userID); err != nil {
			appErr := common.FromDBError(err, "subscription")
			logger.Report(ctx, "lock user for grant failed", appErr, "user_id", userID)
			return appErr
		}
		now := time.Now()
		active, aerr := r.GetActiveByUserID(ctx, userID)
		if aerr != nil && !errors.Is(aerr, gorm.ErrRecordNotFound) {
			appErr := common.FromDBError(aerr, "subscription")
			logger.Report(ctx, "load active subscription for grant failed", appErr, "user_id", userID)
			return appErr
		}
		start, end := RenewalWindow(now, active, def.Months)
		m = &models.Subscription{
			UserID:    userID,
			Plan:      req.Plan,
			Status:    enums.SubscriptionStatusActive,
			Amount:    def.Amount,
			Currency:  def.Currency,
			StartedAt: &start,
			ExpiresAt: &end,
		}
		if note := strings.TrimSpace(req.Note); note != "" {
			m.Note = &note
		}
		if err := r.Create(ctx, m); err != nil {
			appErr := common.FromDBError(err, "subscription")
			logger.Report(ctx, "grant subscription failed", appErr, "user_id", userID)
			return appErr
		}
		return nil
	})
	if runErr != nil {
		if _, ok := runErr.(*common.AppError); ok {
			return nil, runErr
		}
		appErr := common.FromDBError(runErr, "subscription")
		logger.Report(ctx, "grant subscription failed", appErr, "user_id", userID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "subscription granted", "id", m.ID, "user_id", userID, "plan", req.Plan)
	return toSubscriptionResponse(m), nil
}

// Revoke cancels every active subscription row for the user. Zero rows is
// a no-op (not an error) — the admin console's "None" plan option always
// calls this.
func (s *subscriptionService) Revoke(ctx context.Context, userID string) error {
	cancelled, err := s.repo.CancelAllActive(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "revoke subscriptions failed", appErr, "user_id", userID)
		return appErr
	}
	slog.InfoContext(ctx, "subscriptions revoked", "user_id", userID, "count", cancelled)
	return nil
}

func (s *subscriptionService) ListTransactionsBySubscriptionID(ctx context.Context, subscriptionID string) ([]*responses.PaymentTransaction, error) {
	items, err := s.transactions.ListBySubscriptionID(ctx, subscriptionID)
	if err != nil {
		appErr := common.FromDBError(err, "payment transaction")
		logger.Report(ctx, "list payment transactions failed", appErr, "subscription_id", subscriptionID)
		return nil, appErr
	}
	out := make([]*responses.PaymentTransaction, 0, len(items))
	for _, m := range items {
		out = append(out, toPaymentTransactionResponse(m))
	}
	return out, nil
}

func (s *subscriptionService) ListAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string, limit, offset int) ([]*responses.Subscription, int64, error) {
	search = strings.TrimSpace(search)
	items, err := s.repo.ListAll(ctx, status, plan, search, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "list all subscriptions failed", appErr)
		return nil, 0, appErr
	}
	total, err := s.repo.CountAll(ctx, status, plan, search)
	if err != nil {
		appErr := common.FromDBError(err, "subscription")
		logger.Report(ctx, "count all subscriptions failed", appErr)
		return nil, 0, appErr
	}
	out := make([]*responses.Subscription, 0, len(items))
	for _, m := range items {
		out = append(out, toSubscriptionResponse(m))
	}
	return out, total, nil
}
