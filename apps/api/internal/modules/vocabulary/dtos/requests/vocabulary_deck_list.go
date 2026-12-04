package requests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// ListVocabularyDecks filters the deck list. Scope maps to the is_default
// column: "system" = curated decks, "mine" = the caller's own decks.
type ListVocabularyDecks struct {
	common.ListParams `tstype:",extends"`
	CategoryID        *string             `form:"categoryId" json:"categoryId" binding:"omitempty,uuid"`
	PublishStatus     enums.PublishStatus `form:"publishStatus" json:"publishStatus" binding:"omitempty,oneof=draft published"`
	Scope             string              `form:"scope" json:"scope" binding:"omitempty,oneof=all system mine"`
}
