package responses

import "engflex-api/internal/common/enums"

type PricingCatalog struct {
	Free  PricingEntitlements `json:"free"`
	Plans []PricingPlan       `json:"plans"`
	Costs []ActionCost        `json:"costs"`
}

type PricingEntitlements struct {
	Credits       int               `json:"credits"`
	CreditsPeriod enums.UsagePeriod `json:"creditsPeriod"`
}

type PricingPlan struct {
	Plan          enums.SubscriptionPlan `json:"plan"`
	Months        int                    `json:"months"`
	Amount        int64                  `json:"amount"`
	Currency      string                 `json:"currency"`
	Credits       int                    `json:"credits"`
	CreditsPeriod enums.UsagePeriod      `json:"creditsPeriod"`
}
