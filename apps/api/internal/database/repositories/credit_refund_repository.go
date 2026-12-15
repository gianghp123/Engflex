package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// CreditRefundRepository owns the append-only refund ledger's writes.
type CreditRefundRepository interface {
	// CreateGuarded inserts one refund row; false means (source,
	// ledger_ref) already exists — this refund already happened and the
	// caller must fail with a conflict, never apply a second return.
	CreateGuarded(ctx context.Context, m *models.CreditRefund) (bool, error)
	WithTx(tx *gorm.DB) CreditRefundRepository
}

type creditRefundRepository struct{ db *gorm.DB }

func NewCreditRefundRepository(db *gorm.DB) CreditRefundRepository {
	return &creditRefundRepository{db: db}
}

func (r *creditRefundRepository) WithTx(tx *gorm.DB) CreditRefundRepository {
	return &creditRefundRepository{db: tx}
}

func (r *creditRefundRepository) CreateGuarded(ctx context.Context, m *models.CreditRefund) (bool, error) {
	res := r.db.WithContext(ctx).Exec(`
INSERT INTO credit_refunds (admin_id, user_id, source, ledger_ref, amount, requested, period_key, reason)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (source, ledger_ref) DO NOTHING`,
		m.AdminID, m.UserID, string(m.Source), m.LedgerRef, m.Amount, m.Requested, m.PeriodKey, m.Reason)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
