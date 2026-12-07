package requests

import "engflex-api/internal/llm"

// GenerateAIReview is the optional POST body for the paid exam review/plan.
// An omitted body keeps the default English brief.
type GenerateAIReview struct {
	llm.LanguageParam `tstype:",extends"`
}
