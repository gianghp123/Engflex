package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/scenarios/dtos/requests"
	"engflex-api/internal/modules/scenarios/dtos/responses"
	"engflex-api/internal/modules/scenarios/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

type VoiceSettingsController struct {
	service *services.VoiceSettingsService
}

func NewVoiceSettingsController(service *services.VoiceSettingsService) *VoiceSettingsController {
	return &VoiceSettingsController{service: service}
}

// Get godoc
// @Summary      Get voice settings (admin)
// @Tags         admin
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} common.ApiResponse{data=responses.VoiceSettings}
// @Failure      401 {object} common.ApiResponse
// @Failure      403 {object} common.ApiResponse
// @Router       /admin/voice-settings [get]
func (h *VoiceSettingsController) Get(c *gin.Context) {
	m, err := h.service.Get(c.Request.Context())
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VoiceSettings
	_ = utils.Map(&dto, m)
	common.OK(c, "voice settings", dto)
}

// Update godoc
// @Summary      Update voice settings (admin)
// @Tags         admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body body requests.UpdateVoiceSettings true "voice settings"
// @Success      200 {object} common.ApiResponse{data=responses.VoiceSettings}
// @Failure      400 {object} common.ApiResponse
// @Failure      401 {object} common.ApiResponse
// @Failure      403 {object} common.ApiResponse
// @Router       /admin/voice-settings [put]
func (h *VoiceSettingsController) Update(c *gin.Context) {
	var req requests.UpdateVoiceSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.service.Update(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VoiceSettings
	_ = utils.Map(&dto, m)
	common.OK(c, "voice settings updated", dto)
}
