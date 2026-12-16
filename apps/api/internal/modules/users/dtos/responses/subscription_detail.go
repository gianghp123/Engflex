package responses

import (
	accessresponses "engflex-api/internal/modules/access/dtos/responses"
	paymentresponses "engflex-api/internal/modules/payments/dtos/responses"
)

// SubscriptionWithTransactions is one subscription row plus its own payment
// attempts — nested (not embedded: tygo can't resolve an embedded
// cross-package field) so the detail page never has to correlate two lists
// by id client-side.
//
// swaggertype is required: swag cannot resolve cross-package selector types
// in struct fields, so it fails `swag init` without these overrides.
type SubscriptionWithTransactions struct {
	Subscription paymentresponses.Subscription          `json:"subscription" swaggertype:"object"`
	Transactions []*paymentresponses.PaymentTransaction `json:"transactions" swaggertype:"array,object"`
}

// SubscriptionDetail is the admin "user subscription detail" page body: the
// account header, every subscription this user has ever had (newest first,
// each with its own transactions), and their current metered usage state.
type SubscriptionDetail struct {
	User          *User                           `json:"user"`
	Subscriptions []*SubscriptionWithTransactions `json:"subscriptions"`
	Usage         *accessresponses.UserUsage      `json:"usage" swaggertype:"object"`
}
