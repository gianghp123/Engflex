package controllers

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/repositories"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/dtos/responses"
	"engflex-api/internal/modules/exams/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

type ExamController struct {
	catalog  *services.CatalogService
	attempts *services.AttemptService
	costs    accessservices.CreditCostReader
}

// Statistics godoc
// @Summary Get my completed full TOEIC exam statistics
// @Description Practice and unfinished attempts are excluded. Missing scores are null.
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Success 200 {object} common.ApiResponse{data=responses.ExamStatistics}
// @Router /exam-attempts/statistics [get]
func (h *ExamController) Statistics(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	stats, err := h.attempts.Statistics(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.ExamStatistics
	_ = utils.Map(&dto, stats)
	common.OK(c, "exam statistics", dto)
}

func NewExamController(catalog *services.CatalogService, attempts *services.AttemptService, costs accessservices.CreditCostReader) *ExamController {
	return &ExamController{catalog: catalog, attempts: attempts, costs: costs}
}

// ListCategories godoc
// @Summary List exam categories
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param type query string false "exam type (toeic, ielts)"
// @Success 200 {object} common.ApiResponse{data=[]responses.Category}
// @Router /exam-categories [get]
func (h *ExamController) ListCategories(c *gin.Context) {
	h.listCategories(c, true)
}

// AdminListCategories godoc
// @Summary List exam categories for admin management (drafts included)
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param type query string false "exam type (toeic, ielts)"
// @Success 200 {object} common.ApiResponse{data=[]responses.Category}
// @Router /admin/exam-categories [get]
func (h *ExamController) AdminListCategories(c *gin.Context) {
	h.listCategories(c, false)
}

func (h *ExamController) listCategories(c *gin.Context, onlyPublished bool) {
	f := repositories.ExamCategoryFilter{
		Type:          enums.ExamType(c.Query("type")),
		OnlyPublished: onlyPublished,
	}
	items, err := h.catalog.ListCategories(c.Request.Context(), f)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.Category, 0, len(items))
	if err := utils.MapSlice(&dtos, items); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.OK(c, "exam categories", dtos)
}

// ListTests godoc
// @Summary List tests in a category
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param categoryId path string true "category ID"
// @Param search query string false "title search"
// @Param skill query string false "exam skill"
// @Param subType query string false "academic or general_training"
// @Param page query int false "page"
// @Param pageSize query int false "page size"
// @Success 200 {object} common.ApiResponse{data=[]responses.TestMetadata}
// @Router /exam-categories/{categoryId}/tests [get]
func (h *ExamController) ListTests(c *gin.Context) {
	h.listTests(c, false)
}

// AdminListTests godoc
// @Summary List tests in a category for admin management (drafts included)
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param categoryId path string true "category ID"
// @Param search query string false "title search"
// @Param publishStatus query string false "draft or published"
// @Param skill query string false "exam skill"
// @Param subType query string false "academic or general_training"
// @Param page query int false "page"
// @Param pageSize query int false "page size"
// @Success 200 {object} common.ApiResponse{data=[]responses.TestMetadata}
// @Router /admin/exam-categories/{categoryId}/tests [get]
func (h *ExamController) AdminListTests(c *gin.Context) {
	h.listTests(c, true)
}

func (h *ExamController) listTests(c *gin.Context, includeDrafts bool) {
	var req requests.ListExamTests
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	req.Page, req.PageSize = page, pageSize
	items, total, err := h.catalog.ListTests(c.Request.Context(), c.Param("categoryId"), req, includeDrafts)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.TestMetadata, 0, len(items))
	if err := utils.MapSlice(&dtos, items); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.Paginated(c, "exam tests", dtos, page, pageSize, total)
}

// GetTest godoc
// @Summary Get exam test metadata
// @Description Returns category and part or section counts only, without questions or answer-bearing content.
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param id path string true "test UUID"
// @Success 200 {object} common.ApiResponse{data=responses.TestDetail}
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Router /exam-tests/{id} [get]
func (h *ExamController) GetTest(c *gin.Context) {
	test, err := h.catalog.GetTest(c.Request.Context(), c.Param("id"), true)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.TestDetail
	if err := utils.Map(&dto, test); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.OK(c, "exam test", dto)
}

// GetTestBySlug godoc
// @Summary      Get one exam test by slug
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        slug path string true "test slug"
// @Success      200 {object} common.ApiResponse{data=responses.TestDetail}
// @Failure      404 {object} common.ApiResponse
// @Router       /exam-tests/by-slug/{slug} [get]
func (h *ExamController) GetTestBySlug(c *gin.Context) {
	test, err := h.catalog.GetTestBySlug(c.Request.Context(), c.Param("slug"), true)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.TestDetail
	if err := utils.Map(&dto, test); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.OK(c, "exam test", dto)
}

// Start godoc
// @Summary Start an exam attempt
// @Description Each POST creates a new UUID. For TOEIC, Exam mode requires parts 1-7 (120-minute deadline). For IELTS, Exam mode requires all sections for the skill (Reading 60 min, Listening 40 min, Writing 60 min). Practice mode selects a non-empty subset and has no deadline. Do not retry POST automatically; recover the attempt ID from history.
// @Tags exams
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "test ID"
// @Param body body requests.StartAttempt true "mode and selected parts"
// @Success 201 {object} common.ApiResponse{data=responses.ExamAttempt}
// @Router /exam-tests/{id}/attempts [post]
func (h *ExamController) Start(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req requests.StartAttempt
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	attempt, err := h.attempts.Start(c.Request.Context(), middleware.UserID(c), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.ExamAttempt
	if err := utils.Map(&dto, attempt); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	h.decorateAttempt(&dto)
	common.Created(c, "exam attempt started", dto)
}

// ListAttempts godoc
// @Summary List my exam attempts
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param page query int false "page"
// @Param pageSize query int false "page size"
// @Param type query string false "exam type (toeic, ielts)"
// @Param status query string false "in_progress, completed, or abandoned"
// @Param from query string false "created-at lower bound (RFC3339)"
// @Param to query string false "created-at upper bound (RFC3339)"
// @Success 200 {object} common.ApiResponse{data=[]responses.ExamAttemptSummary}
// @Router /exam-attempts [get]
func (h *ExamController) ListAttempts(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req requests.ListExamAttempts
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	req.Page, req.PageSize = page, pageSize
	items, total, err := h.attempts.List(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.ExamAttemptSummary, 0, len(items))
	if err := utils.MapSlice(&dtos, items); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.Paginated(c, "exam attempts", dtos, page, pageSize, total)
}

// CancelAttempt godoc
// @Summary Cancel my exam attempt
// @Description Preserves saved answers. Expired exams are finalized instead. Closed attempts return their existing state.
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param id path string true "attempt UUID"
// @Success 200 {object} common.ApiResponse{data=responses.ExamAttemptSummary}
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Router /exam-attempts/{id}/cancel [post]
func (h *ExamController) CancelAttempt(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	attempt, err := h.attempts.Cancel(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.ExamAttemptSummary
	if err := utils.Map(&dto, attempt); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	common.OK(c, "exam attempt cancellation processed", dto)
}

// GetAttempt godoc
// @Summary Get my exam attempt
// @Description Owner-only. In-progress payload omits answer keys, translations and transcripts. Completed payload includes review content. An expired attempt is finalized using saved answers before returning.
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param id path string true "attempt ID"
// @Success 200 {object} common.ApiResponse{data=responses.ReviewAttempt}
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Router /exam-attempts/{id} [get]
func (h *ExamController) GetAttempt(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	attempt, err := h.attempts.Get(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	if attempt.Status == enums.AttemptStatusCompleted {
		var dto responses.ReviewAttempt
		if err := utils.Map(&dto, attempt); err != nil {
			common.Fail(c, common.Internal())
			return
		}
		h.decorateReview(&dto)
		common.OK(c, "exam attempt", dto)
		return
	}
	var dto responses.ExamAttempt
	if err := utils.Map(&dto, attempt); err != nil {
		common.Fail(c, common.Internal())
		return
	}
	h.decorateAttempt(&dto)
	common.OK(c, "exam attempt", dto)
}

// PatchAttempt godoc
// @Summary Save answers or submit and grade my attempt
// @Description revision is required. Each answer replaces selectedKey, selectedKeys, textValue and flagged. Use selectedKey:null to clear. submit:true applies the final batch and grades atomically. Completed submit retries return the previous snapshot. Stale revisions return 409; GET again. Late saves return 409 after finalization; late submit grades saved answers only.
// @Tags exams
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "attempt UUID"
// @Param body body requests.PatchAttempt true "Save or submit"
// @Success 200 {object} common.ApiResponse{data=responses.ReviewAttempt}
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Failure 409 {object} common.ApiResponse
// @Router /exam-attempts/{id} [patch]
func (h *ExamController) PatchAttempt(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req requests.PatchAttempt
	decoder := json.NewDecoder(io.LimitReader(c.Request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		common.Fail(c, common.BadRequest("invalid patch body"))
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		common.Fail(c, common.BadRequest("invalid trailing body"))
		return
	}
	m, err := h.attempts.Patch(c.Request.Context(), middleware.UserID(c), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	if m.Status == enums.AttemptStatusCompleted {
		var dto responses.ReviewAttempt
		_ = utils.Map(&dto, m)
		h.decorateReview(&dto)
		common.OK(c, "exam attempt", dto)
		return
	}
	var dto responses.ExamAttempt
	_ = utils.Map(&dto, m)
	h.decorateAttempt(&dto)
	common.OK(c, "exam attempt", dto)
}

// decorateAttempt stamps the paid-AI badge costs on an in-progress attempt
// view; decorateReview does the same for a completed review view. Both read
// the injected reader (the access snapshot in production), set after the
// blanket Map.
func (h *ExamController) decorateAttempt(dto *responses.ExamAttempt) {
	if dto == nil {
		return
	}
	dto.AIReviewCreditCost = h.costs.CreditCost(accessservices.ActionExamReview)
	dto.StudyPlanCreditCost = h.costs.CreditCost(accessservices.ActionStudyPlan)
}

// decorateReview stamps the paid-AI badge costs on a completed review view.
func (h *ExamController) decorateReview(dto *responses.ReviewAttempt) {
	if dto == nil {
		return
	}
	dto.AIReviewCreditCost = h.costs.CreditCost(accessservices.ActionExamReview)
	dto.StudyPlanCreditCost = h.costs.CreditCost(accessservices.ActionStudyPlan)
}
