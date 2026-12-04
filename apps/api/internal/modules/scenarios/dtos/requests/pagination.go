package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListScenarios pages the scenario catalog, optionally topic-filtered.
type ListScenarios struct {
	common.ListParams `tstype:",extends"`
	TopicID           *string `form:"topicId" json:"topicId"`
	// Random orders by random() instead of newest-first — the home card picks
	// two surprises, no schema support needed.
	Random        bool                     `form:"random" json:"random"`
	PublishStatus enums.PublishStatus      `form:"publishStatus" json:"publishStatus" binding:"omitempty,oneof=draft published"`
	CEFRLevel     enums.ScenarioDifficulty `form:"cefrLevel" json:"cefrLevel" binding:"omitempty,oneof=A1 A2 B1 B1+ B2 C1"`
}
