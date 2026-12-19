package enums

// UsageRefType names the entity a reservation is held against — the
// idempotency base key is derived from it.
type UsageRefType string

const (
	UsageRefTypeConversation    UsageRefType = "conversation"
	UsageRefTypeWritingActivity UsageRefType = "writing_activity"
)
