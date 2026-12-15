package models

import (
	"time"

	"engflex-api/internal/common/enums"
)

// CreditRefund is one append-only credit return (faults F5/F9). The row
// and the counter decrement are written in the same transaction;
// UNIQUE (source, ledger_ref) is the cross-path guard.
type CreditRefund struct {
	ID        string                   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	AdminID   string                   `gorm:"not null;default:''" json:"adminId"`
	UserID    string                   `gorm:"not null;index:idx_credit_refunds_user,priority:1" json:"userId"`
	Source    enums.CreditRefundSource `gorm:"not null" json:"source"`
	LedgerRef string                   `gorm:"not null;unique:idx_credit_refunds_source_ref,priority:1" json:"ledgerRef"`
	Amount    int                      `gorm:"not null" json:"amount"`
	Requested int                      `gorm:"not null" json:"requested"`
	PeriodKey string                   `gorm:"not null" json:"periodKey"`
	Reason    string                   `gorm:"not null;default:''" json:"reason"`
	CreatedAt time.Time                `gorm:"autoCreateTime" json:"createdAt"`
}

func (CreditRefund) TableName() string { return "credit_refunds" }
