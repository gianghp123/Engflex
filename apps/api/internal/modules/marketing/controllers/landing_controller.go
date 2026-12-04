package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/marketing/services"
)

type LandingController struct {
	service *services.LandingService
}

func NewLandingController(service *services.LandingService) *LandingController {
	return &LandingController{service: service}
}

// Get godoc
// @Summary      Public landing catalog
// @Description  Published lesson/section counts, explained-question count, roleplay topics/counts, and the scenario CEFR range. No auth.
// @Tags         marketing
// @Produce      json
// @Success      200 {object} common.ApiResponse{data=responses.LandingCatalog}
// @Failure      503 {object} common.ApiResponse
// @Router       /marketing/landing [get]
func (h *LandingController) Get(c *gin.Context) {
	out, err := h.service.Get(c.Request.Context())
	if err != nil {
		common.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	common.OK(c, "ok", out)
}
