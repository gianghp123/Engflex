package enums

// CounterKind names a metered resource. The single-currency economy has one:
// ai_credit. The voice allowance is the action price plus the duration cap.
type CounterKind string

const (
	CounterKindAICredit CounterKind = "ai_credit"
)
