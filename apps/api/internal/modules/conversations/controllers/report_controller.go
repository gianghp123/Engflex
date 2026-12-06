package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/conversations/dtos/requests"
	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/modules/conversations/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

type ConversationReportController struct {
	reports *services.ConversationReportService
}

func NewConversationReportController(reports *services.ConversationReportService) *ConversationReportController {
	return &ConversationReportController{reports: reports}
}

// Create godoc
// @Summary      Report a problem with a conversation
// @Tags         conversations
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "conversation id"
// @Param        request body requests.CreateConversationReport true "report"
// @Success      201 {object} common.ApiResponse{data=responses.ConversationReport}
// @Failure      400 {object} common.ApiResponse
// @Failure      404 {object} common.ApiResponse
// @Router       /conversations/{id}/report [post]
func (h *ConversationReportController) Create(c *gin.Context) {
	var req requests.CreateConversationReport
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	row, err := h.reports.Create(c.Request.Context(), middleware.UserID(c), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.ConversationReport
	_ = utils.Map(&dto, row)
	common.Created(c, "report created", dto)
}

// List godoc
// @Summary      List conversation reports (admin)
// @Tags         admin-conversations
// @Security     BearerAuth
// @Produce      json
// @Param        status query string false "open, resolved, dismissed"
// @Param        page query int false "page"
// @Param        pageSize query int false "page size"
// @Success      200 {object} common.ApiResponse{data=[]responses.ConversationReport}
// @Router       /admin/conversation-reports [get]
func (h *ConversationReportController) List(c *gin.Context) {
	var req requests.ListConversationReports
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	rows, total, err := h.reports.List(c.Request.Context(), req.Status, page, pageSize)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.ConversationReport, 0, len(rows))
	_ = utils.MapSlice(&dtos, rows)
	common.Paginated(c, "reports listed", dtos, page, pageSize, total)
}

// Resolve godoc
// @Summary      Resolve or dismiss a conversation report (admin)
// @Tags         admin-conversations
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "report id"
// @Param        request body requests.ResolveConversationReport true "resolution"
// @Success      200 {object} common.ApiResponse{data=responses.ConversationReport}
// @Failure      409 {object} common.ApiResponse
// @Router       /admin/conversation-reports/{id}/resolve [post]
func (h *ConversationReportController) Resolve(c *gin.Context) {
	var req requests.ResolveConversationReport
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	row, err := h.reports.Resolve(c.Request.Context(), middleware.UserID(c), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.ConversationReport
	_ = utils.Map(&dto, row)
	common.OK(c, "report resolved", dto)
}

// Attention godoc
// @Summary      List stale live conversations (admin)
// @Tags         admin-conversations
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} common.ApiResponse{data=[]responses.SessionAttention}
// @Router       /admin/conversations/attention [get]
func (h *ConversationReportController) Attention(c *gin.Context) {
	rows, err := h.reports.Attention(c.Request.Context(), 50)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.SessionAttention, 0, len(rows))
	_ = utils.MapSlice(&dtos, rows)
	common.OK(c, "attention listed", dtos)
}

// RefundConversation godoc
// @Summary      Refund a conversation's committed charge (admin)
// @Tags         admin-conversations
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "conversation id"
// @Param        request body requests.RefundConversation true "reason"
// @Success      200 {object} common.ApiResponse{data=responses.RefundResult}
// @Router       /admin/conversations/{id}/refund [post]
func (h *ConversationReportController) RefundConversation(c *gin.Context) {
	var req requests.RefundConversation
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	credits, err := h.reports.RefundConversation(c.Request.Context(), middleware.UserID(c), c.Param("id"), req.Reason)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "conversation refunded", responses.RefundResult{RefundedCredits: credits})
}
