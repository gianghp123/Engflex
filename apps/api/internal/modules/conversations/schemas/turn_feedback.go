package schemas

import (
	"engflex-api/internal/database/models"
	"engflex-api/internal/llm"
)

const TurnFeedbackSchemaName = "turn_feedback"

// TurnFeedbackSchema is the strict JSON schema for models.TurnFeedback. The
// model's pointer fields must stay nullable: reason, language and contextual
// are legitimately null, so the schema wraps them in anyOf[..., null].
var TurnFeedbackSchema = llm.MakeNullable(
	llm.GenerateSchema[models.TurnFeedback](),
	[]string{"relevance", "reason"},
	[]string{"alternatives", "language"},
	[]string{"alternatives", "contextual"},
)
