package enums

// ConversationReportCategory is the closed set of user report reasons.
type ConversationReportCategory string

const (
	ConversationReportCategorySessionError ConversationReportCategory = "session_error"
	ConversationReportCategoryAudioProblem ConversationReportCategory = "audio_problem"
	ConversationReportCategoryBilling      ConversationReportCategory = "billing"
	ConversationReportCategoryOther        ConversationReportCategory = "other"
)
