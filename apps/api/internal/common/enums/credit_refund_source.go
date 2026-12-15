package enums

// CreditRefundSource names the surface that returned credits. Internal
// only — never crosses a wire DTO, so no tygo mapping is required.
type CreditRefundSource string

const (
	CreditRefundSourceReport       CreditRefundSource = "report"
	CreditRefundSourceConversation CreditRefundSource = "conversation"
	CreditRefundSourceEngineLoss   CreditRefundSource = "engine_loss"
	CreditRefundSourceUserCredit   CreditRefundSource = "user_credit"
)
