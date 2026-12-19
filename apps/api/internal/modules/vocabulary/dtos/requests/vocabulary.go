package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListVocabulary filters the shared dictionary. The learner hub lives on
// /user-vocabulary and keeps its client-side filter/sort (capped at
// MaxUserWords); this DTO is the admin dictionary surface only.
type ListVocabulary struct {
	common.ListParams `tstype:",extends"`
	CEFR              enums.CEFR          `form:"cefr" json:"cefr" binding:"omitempty,oneof=A1 A2 B1 B2 C1 C2"`
	PublishStatus     enums.PublishStatus `form:"publishStatus" json:"publishStatus" binding:"omitempty,oneof=draft published"`
}

// WordAudio asks for lazy TTS pronunciation of any term from lesson feedback
// (not necessarily a dictionary item).
type WordAudio struct {
	Term string `json:"term" binding:"required,max=255"`
}
