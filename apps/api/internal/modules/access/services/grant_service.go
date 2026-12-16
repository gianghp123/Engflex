package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
)

// ErrGrantAlreadyApplied is returned when the ledger_ref already exists:
// the same grant happened and must never run twice. Grant maps it to 409.
var ErrGrantAlreadyApplied = errors.New("credit grant already applied")

// CreditGranter is the narrow seam the admin grant surface programs against:
// one ledger row + one atomic current-period granted increment.
type CreditGranter interface {
	Grant(ctx context.Context, in GrantInput) (int, error)
}

// PeriodResolver cuts the current period key for a user's plan — the period
// a grant lands in and expires with.
type PeriodResolver interface {
	CurrentPeriodKey(ctx context.Context, userID string) (string, error)
}

type GrantInput struct {
	Actor     string
	UserID    string
	LedgerRef string // client-generated grantId (double-submit guard)
	Reason    string
	Amount    int
}

type GrantService struct {
	grants   repositories.CreditGrantRepository
	counters repositories.UsageCounterRepository
	tx       repositories.TransactionManager
	periods  PeriodResolver
}

func NewGrantService(grants repositories.CreditGrantRepository, counters repositories.UsageCounterRepository, tx repositories.TransactionManager, periods PeriodResolver) *GrantService {
	return &GrantService{grants: grants, counters: counters, tx: tx, periods: periods}
}

// Grant adds Amount AI credits to the target user's current-period allowance.
// The ledger row and the counter increment share one transaction; a replay of
// the same LedgerRef maps to 409 already_granted.
func (s *GrantService) Grant(ctx context.Context, in GrantInput) (int, error) {
	if in.LedgerRef == "" || in.Amount <= 0 {
		return 0, fmt.Errorf("credit grant requires ledgerRef and a positive amount")
	}
	periodKey, err := s.periods.CurrentPeriodKey(ctx, in.UserID)
	if err != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "credit grant period resolution failed", appErr,
			"userID", in.UserID, "cause", err.Error())
		return 0, appErr
	}
	err = s.tx.Run(ctx, func(tx *gorm.DB) error {
		created, err := s.grants.WithTx(tx).CreateGuarded(ctx, &models.CreditGrant{
			AdminID: in.Actor, UserID: in.UserID, LedgerRef: in.LedgerRef,
			Amount: in.Amount, PeriodKey: periodKey, Reason: in.Reason,
		})
		if err != nil {
			return err
		}
		if !created {
			return ErrGrantAlreadyApplied
		}
		return s.counters.WithTx(tx).Grant(ctx, in.UserID, enums.CounterKindAICredit, periodKey, in.Amount)
	})
	if err != nil {
		if errors.Is(err, ErrGrantAlreadyApplied) {
			appErr := common.Conflict("credits were already granted").WithCode("already_granted")
			logger.Report(ctx, "credit grant replay rejected", appErr,
				"userID", in.UserID, "ledgerRef", in.LedgerRef)
			return 0, appErr
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "credit grant failed", appErr,
			"userID", in.UserID, "ledgerRef", in.LedgerRef, "cause", err.Error())
		return 0, appErr
	}
	slog.InfoContext(ctx, "credits granted",
		"userID", in.UserID, "adminID", in.Actor, "ledgerRef", in.LedgerRef,
		"amount", in.Amount, "periodKey", periodKey, "reason", in.Reason)
	return in.Amount, nil
}
