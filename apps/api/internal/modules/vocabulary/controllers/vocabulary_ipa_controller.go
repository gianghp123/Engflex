package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/server/middleware"
)

// VocabularyIPAController exposes the dictionary provider's IPA lookup.
type VocabularyIPAController struct {
	ipa services.VocabularyIPAService
}

// NewVocabularyIPAController wires the controller to the IPA service.
func NewVocabularyIPAController(ipa services.VocabularyIPAService) *VocabularyIPAController {
	return &VocabularyIPAController{ipa: ipa}
}

// Get godoc
// @Summary      Get the IPA transcription of a term
// @Description  DB-first: a stored details.ipa is returned without an upstream call. A term with no dictionary IPA returns 200 with an empty string.
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        term query string true "term"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyIPA}
// @Router       /vocabulary-items/ipa [get]
func (h *VocabularyIPAController) Get(c *gin.Context) {
	ipa, err := h.ipa.Get(c.Request.Context(), middleware.UserID(c), c.Query("term"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "vocabulary ipa", responses.VocabularyIPA{IPA: ipa})
}
