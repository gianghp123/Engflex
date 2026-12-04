package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/assist/dtos/requests"
	"engflex-api/internal/modules/assist/dtos/responses"
	"engflex-api/internal/modules/assist/services"
)

// TranslateController serves the selection popover's translation.
type TranslateController struct {
	svc services.TranslateService
}

// NewTranslateController wires the controller to the service.
func NewTranslateController(svc services.TranslateService) *TranslateController {
	return &TranslateController{svc: svc}
}

// Translate godoc
// @Summary      Translate a selected passage
// @Description  Read-only: returns the translation; nothing is stored.
// @Tags         assist
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.Translate true "text and target language"
// @Success      200 {object} common.ApiResponse{data=responses.Translation}
// @Router       /assist/translate [post]
func (h *TranslateController) Translate(c *gin.Context) {
	var req requests.Translate
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	translated, err := h.svc.Translate(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	// The explicit local keeps the swagger annotation's responses.Translation
	// reference resolvable without an unused-import suppression.
	dto := responses.Translation{Translation: translated.Translation}
	common.OK(c, "translated", dto)
}
