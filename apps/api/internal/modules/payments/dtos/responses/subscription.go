package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

// Subscription is one premium-package row, learner- and admin-facing alike.
type Subscription struct {
	ID        string                   `json:"id"`
	UserID    string                   `json:"userId"`
	Plan      enums.SubscriptionPlan   `json:"plan"`
	Status    enums.SubscriptionStatus `json:"status"`
	Amount    int64                    `json:"amount"`
	Currency  string                   `json:"currency"`
	StartedAt *time.Time               `json:"startedAt"`
	ExpiresAt *time.Time               `json:"expiresAt"`
	// Note is the admin's reason for granting this by hand; absent on
	// subscriptions that came from a payment.
	Note      *string   `json:"note,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PaymentTransaction is one SePay checkout attempt against a subscription —
// the admin console's payment-attempt audit trail. RawResponse is
// deliberately omitted: it's the provider's full callback payload, not fit
// for a UI table.
type PaymentTransaction struct {
	ID             string                         `json:"id"`
	SubscriptionID string                         `json:"subscriptionId"`
	Provider       string                         `json:"provider"`
	ProviderTxnRef string                         `json:"providerTxnRef"`
	ProviderTxnNo  *string                        `json:"providerTxnNo"`
	Amount         int64                          `json:"amount"`
	Status         enums.PaymentTransactionStatus `json:"status"`
	ResponseCode   *string                        `json:"responseCode"`
	CreatedAt      time.Time                      `json:"createdAt"`
	UpdatedAt      time.Time                      `json:"updatedAt"`
}

// Plan is one fixed-duration package's current price, admin-editable.
type Plan struct {
	Plan      enums.SubscriptionPlan `json:"plan"`
	Months    int                    `json:"months"`
	Amount    int64                  `json:"amount"`
	Currency  string                 `json:"currency"`
	IsActive  bool                   `json:"isActive"`
	UpdatedAt time.Time              `json:"updatedAt"`
	// Entitlement summary for the pricing table (spec §10): filled from the
	// plan_feature_limits catalog, not hardcoded, so admin edits flow through.
	Credits int `json:"credits"`
}

// SepayCheckoutSession is the SePay hand-off: no redirect — the frontend
// renders QRUrl inline and the learner pays by scanning it in their own
// banking app, then the frontend polls GetStatus(Reference) until it
// settles.
type SepayCheckoutSession struct {
	QRUrl             string     `json:"qrUrl"`
	Reference         string     `json:"reference"`
	Amount            int64      `json:"amount"`
	BankAccountNumber string     `json:"bankAccountNumber"`
	BankShortName     string     `json:"bankShortName"`
	AccountHolderName string     `json:"accountHolderName"`
	ActiveUntil       *time.Time `json:"activeUntil,omitempty"`
}

// SepayStatus is one poll result for a reference returned by
// SepayCheckoutSession. Status mirrors enums.PaymentTransactionStatus
// ("pending"/"succeeded"/"failed") as a plain string rather than the typed
// enum — the frontend only branches on the three literal values, not on
// package-level semantics.
type SepayStatus struct {
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expiresAt"`
}
