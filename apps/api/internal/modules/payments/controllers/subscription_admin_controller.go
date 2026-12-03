package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/payments/dtos/requests"
	"engflex-api/internal/modules/payments/services"
	"engflex-api/internal/utils"
)

// SubscriptionAdminController exposes the admin-wide subscriptions view
// (every user), distinct from the per-user history already on
// /admin/users/:id/subscriptions.
type SubscriptionAdminController struct {
	service services.SubscriptionService
}

// NewSubscriptionAdminController wires the controller to the service.
func NewSubscriptionAdminController(service services.SubscriptionService) *SubscriptionAdminController {
	return &SubscriptionAdminController{service: service}
}

// List godoc
// @Summary      List subscriptions across every user (admin)
// @Tags         admin-premium
// @Security     BearerAuth
// @Produce      json
// @Param        search query string false "user id substring"
// @Param        status query string false "pending|active|expired|cancelled|failed"
// @Param        plan query string false "1m|3m|12m"
// @Param        page query int false "page"
// @Param        pageSize query int false "page size"
// @Success      200 {object} common.ApiResponse{data=[]responses.Subscription}
// @Router       /admin/premium/subscriptions [get]
func (h *SubscriptionAdminController) List(c *gin.Context) {
	var req requests.ListSubscriptions
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	req.Page, req.PageSize = page, pageSize
	offset := utils.Offset(page, pageSize)
	items, total, err := h.service.ListAll(c.Request.Context(), req.Status, req.Plan, req.Search, pageSize, offset)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Paginated(c, "subscriptions listed", items, page, pageSize, total)
}
