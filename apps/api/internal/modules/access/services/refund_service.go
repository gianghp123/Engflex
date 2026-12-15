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

// ErrRefundAlreadyApplied is returned when the (source, ledger_ref) pair
// already has a ledger row: the same refund happened and must never run
// twice. Refund maps it onto a 409.
var ErrRefundAlreadyApplied = errors.New("refund already applied")

// CreditRefunder is the narrow seam every refund surface programs against:
// the report resolve, the direct conversation refund, the engine-loss
// path, and the admin user-credit refund all go through one service so
// every return is one ledger row + one clamped counter decrement.
type CreditRefunder interface {
	Refund(ctx context.Context, in RefundInput) (int, error)
	RefundTx(ctx context.Context, tx *gorm.DB, in RefundInput) (int, error)
}

// PeriodResolver cuts the current period key for a user's plan — the key a
// refund must land in (fault F4: never the event's closed period).
type PeriodResolver interface {
	CurrentPeriodKey(ctx context.Context, userID string) (string, error)
}

type RefundInput struct {
	Actor          string
	UserID         string
	Source         enums.CreditRefundSource
	LedgerRef      string // report id | conversation id | admin refundId
	ConversationID string // empty for user_credit
	Reason         string
	Requested      int // user_credit only; 0 => derive from committed events
}

type RefundService struct {
	refunds  repositories.CreditRefundRepository
	events   repositories.UsageEventRepository
	counters repositories.UsageCounterRepository
	tx       repositories.TransactionManager
	periods  PeriodResolver
}

func NewRefundService(refunds repositories.CreditRefundRepository, events repositories.UsageEventRepository, counters repositories.UsageCounterRepository, tx repositories.TransactionManager, periods PeriodResolver) *RefundService {
	return &RefundService{refunds: refunds, events: events, counters: counters, tx: tx, periods: periods}
}

// Refund runs RefundTx in its own transaction and maps errors for the wire:
// ErrRefundAlreadyApplied -> 409, anything else -> 503 policy_unavailable.
func (s *RefundService) Refund(ctx context.Context, in RefundInput) (int, error) {
	var total int
	err := s.tx.Run(ctx, func(tx *gorm.DB) error {
		var err error
		total, err = s.RefundTx(ctx, tx, in)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrRefundAlreadyApplied) {
			appErr := common.Conflict("this refund was already applied").WithCode("already_refunded")
			logger.Report(ctx, "credit refund replay rejected", appErr,
				"userID", in.UserID, "source", string(in.Source), "ledgerRef", in.LedgerRef)
			return 0, appErr
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "credit refund failed", appErr,
			"userID", in.UserID, "source", string(in.Source), "ledgerRef", in.LedgerRef, "cause", err.Error())
		return 0, appErr
	}
	return total, nil
}

func (s *RefundService) RefundTx(ctx context.Context, tx *gorm.DB, in RefundInput) (int, error) {
	if in.Source == enums.CreditRefundSourceUserCredit {
		return s.refundUserCreditTx(ctx, tx, in)
	}
	return s.refundConversationTx(ctx, tx, in)
}

func (s *RefundService) refundConversationTx(ctx context.Context, tx *gorm.DB, in RefundInput) (int, error) {
	if in.ConversationID == "" || in.LedgerRef == "" {
		return 0, fmt.Errorf("conversation refund requires conversationID and ledgerRef")
	}
	events := s.events.WithTx(tx)
	counters := s.counters.WithTx(tx)
	keys := voiceChargeKeys("conversation:" + in.ConversationID)

	// Read before flip: a nothing-to-refund must leave the charge intact.
	committed, err := events.ListCommittedByKeys(ctx, in.UserID, keys)
	if err != nil {
		return 0, err
	}
	requested := 0
	for _, e := range committed {
		requested += e.Amount
	}
	if requested == 0 {
		slog.InfoContext(ctx, "credit refund skipped: nothing committed",
			"userID", in.UserID, "source", string(in.Source), "ledgerRef", in.LedgerRef)
		return 0, nil
	}

	// Fault F4: the credit must be usable — it lands in the CURRENT
	// period, clamped at current usage, never in the event's closed one.
	periodKey, err := s.periods.CurrentPeriodKey(ctx, in.UserID)
	if err != nil {
		return 0, err
	}
	actual, err := counters.RefundUpTo(ctx, in.UserID, enums.CounterKindAICredit, periodKey, requested)
	if err != nil {
		return 0, err
	}
	if actual == 0 {
		slog.InfoContext(ctx, "credit refund skipped: no current-period usage",
			"userID", in.UserID, "source", string(in.Source), "ledgerRef", in.LedgerRef, "requested", requested)
		return 0, nil
	}

	flipped, err := events.RefundCommitted(ctx, in.UserID, keys)
	if err != nil {
		return 0, err
	}
	// A concurrent refund of the same charge may have flipped these rows
	// first (distinct ledger_ref, so the ledger guard cannot see it): a
	// flip smaller than the locked pre-read is stale, and inserting a
	// ledger row for it would return the credit twice. Fail closed — the
	// error rolls the transaction back, undoing the decrement above.
	flippedTotal := 0
	for _, e := range flipped {
		flippedTotal += e.Amount
	}
	if flippedTotal < requested {
		return 0, ErrRefundAlreadyApplied
	}
	created, err := s.refunds.WithTx(tx).CreateGuarded(ctx, &models.CreditRefund{
		AdminID: in.Actor, UserID: in.UserID, Source: in.Source, LedgerRef: in.LedgerRef,
		Amount: actual, Requested: requested, PeriodKey: periodKey, Reason: in.Reason,
	})
	if err != nil {
		return 0, err
	}
	if !created {
		return 0, ErrRefundAlreadyApplied
	}
	slog.InfoContext(ctx, "credits refunded",
		"userID", in.UserID, "adminID", in.Actor, "source", string(in.Source),
		"ledgerRef", in.LedgerRef, "requested", requested, "refunded", actual, "periodKey", periodKey)
	return actual, nil
}

func (s *RefundService) refundUserCreditTx(ctx context.Context, tx *gorm.DB, in RefundInput) (int, error) {
	if in.LedgerRef == "" || in.Requested <= 0 {
		return 0, fmt.Errorf("user credit refund requires ledgerRef and a positive amount")
	}
	periodKey, err := s.periods.CurrentPeriodKey(ctx, in.UserID)
	if err != nil {
		return 0, err
	}
	counters := s.counters.WithTx(tx)
	actual, err := counters.RefundUpTo(ctx, in.UserID, enums.CounterKindAICredit, periodKey, in.Requested)
	if err != nil {
		return 0, err
	}
	if actual == 0 {
		slog.InfoContext(ctx, "credit refund skipped: no current-period usage",
			"userID", in.UserID, "requested", in.Requested, "periodKey", periodKey)
		return 0, nil
	}
	created, err := s.refunds.WithTx(tx).CreateGuarded(ctx, &models.CreditRefund{
		AdminID: in.Actor, UserID: in.UserID, Source: in.Source, LedgerRef: in.LedgerRef,
		Amount: actual, Requested: in.Requested, PeriodKey: periodKey, Reason: in.Reason,
	})
	if err != nil {
		return 0, err
	}
	if !created {
		return 0, ErrRefundAlreadyApplied
	}
	slog.InfoContext(ctx, "credits refunded",
		"userID", in.UserID, "adminID", in.Actor, "source", string(in.Source),
		"ledgerRef", in.LedgerRef, "requested", in.Requested, "refunded", actual, "periodKey", periodKey)
	return actual, nil
}
