package enums

// AccessAction is a user-facing metered or free capability. The closed set
// is shared by the policy evaluator, the usage ledger, and the admin pricing
// API; only the two paid members have an action_credit_costs row.
type AccessAction string

const (
	AccessActionFreeTalkStart AccessAction = "free_talk_start"
	AccessActionScenarioStart AccessAction = "scenario_start"
	AccessActionWritingScore  AccessAction = "writing_score"
	AccessActionPronunciation AccessAction = "pronunciation"
)
