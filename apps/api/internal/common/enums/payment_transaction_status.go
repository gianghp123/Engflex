package enums

// PaymentTransactionStatus is one SePay checkout attempt's own lifecycle —
// separate from SubscriptionStatus because a user can retry a failed or
// abandoned attempt, and the transaction row is the idempotency key for
// SePay's webhook callback (one attempt, one provider_txn_ref).
type PaymentTransactionStatus string

const (
	PaymentTransactionStatusPending   PaymentTransactionStatus = "pending"
	PaymentTransactionStatusSucceeded PaymentTransactionStatus = "succeeded"
	PaymentTransactionStatusFailed    PaymentTransactionStatus = "failed"
)
