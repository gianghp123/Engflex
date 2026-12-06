package enums

// ConversationReportStatus is the support triage state.
type ConversationReportStatus string

const (
	ConversationReportStatusOpen      ConversationReportStatus = "open"
	ConversationReportStatusResolved  ConversationReportStatus = "resolved"
	ConversationReportStatusDismissed ConversationReportStatus = "dismissed"
)
