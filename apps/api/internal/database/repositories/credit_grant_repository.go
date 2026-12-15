package repositories

import (
	"context"

	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// CreditGrantRepository owns the append-only grant ledger's writes.
type CreditGrantRepository interface {
	// CreateGuarded inserts one grant row; false means ledger_ref already
	// exists — this grant already happened and the caller must fail with a
	// conflict, never apply the bonus twice.
	CreateGuarded(ctx context.Context, m *models.CreditGrant) (bool, error)
	WithTx(tx *gorm.DB) CreditGrantRepository
}

type creditGrantRepository struct{ db *gorm.DB }

func NewCreditGrantRepository(db *gorm.DB) CreditGrantRepository {
	return &creditGrantRepository{db: db}
}

func (r *creditGrantRepository) WithTx(tx *gorm.DB) CreditGrantRepository {
	return &creditGrantRepository{db: tx}
}

func (r *creditGrantRepository) CreateGuarded(ctx context.Context, m *models.CreditGrant) (bool, error) {
	res := r.db.WithContext(ctx).Exec(`
INSERT INTO credit_grants (admin_id, user_id, ledger_ref, amount, period_key, reason)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (ledger_ref) DO NOTHING`,
		m.AdminID, m.UserID, m.LedgerRef, m.Amount, m.PeriodKey, m.Reason)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}
