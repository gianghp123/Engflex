package models

import "time"

// CreditGrant is one append-only admin credit grant: a standalone bonus
// allowance for the user's current period. The row and the counter granted
// increment are written in the same transaction; UNIQUE ledger_ref guards
// against double submits.
type CreditGrant struct {
	ID        string    `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	AdminID   string    `gorm:"not null;default:''" json:"adminId"`
	UserID    string    `gorm:"not null;index:idx_credit_grants_user,priority:1" json:"userId"`
	LedgerRef string    `gorm:"not null;unique" json:"ledgerRef"`
	Amount    int       `gorm:"not null" json:"amount"`
	PeriodKey string    `gorm:"not null" json:"periodKey"`
	Reason    string    `gorm:"not null;default:''" json:"reason"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

func (CreditGrant) TableName() string { return "credit_grants" }
