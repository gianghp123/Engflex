package common

// Wire-stable error codes for entitlement and quota failures. The web
// branches on these (surfaced through the envelope's data field), never on
// human message text. Values mirror the spec §9 contract and the OpenMeter
// reason taxonomy (spec §16.4).
const (
	// CodeSessionRequired marks a 403: the conversation has no active session,
	// so its turn cannot be analyzed.
	CodeSessionRequired = "session_required"
	// CodeFeatureNotInPlan marks a 403: the counter/feature exists but is
	// disabled for the plan.
	CodeFeatureNotInPlan = "feature_not_in_plan"
	// CodeInsufficientCredits marks a 429: the ai_credit limit is reached.
	CodeInsufficientCredits = "insufficient_credits"
	// CodeRateLimited marks a 429: inline-AI per-user rate limit.
	CodeRateLimited = "rate_limited"
	// CodePolicyUnavailable marks a 503: the policy/usage store is down;
	// paid AI fails closed (spec §12).
	CodePolicyUnavailable = "policy_unavailable"
	// CodeAIUnavailable marks a 503 retryable: the LLM/voice engine failed.
	// Completion-critical AI still attaches its fallback part.
	CodeAIUnavailable = "ai_unavailable"
	// CodeActiveConversation marks a 409: the caller already has a fresh
	// pending or live voice conversation; finish it (or let its lease expire)
	// before creating another.
	CodeActiveConversation = "active_conversation"
)
