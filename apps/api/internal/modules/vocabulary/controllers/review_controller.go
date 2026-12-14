package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

// ReviewController exposes the FSRS review loop over HTTP: the due queue,
// the grading mutation, and one item's review history.
type ReviewController struct {
	service services.ReviewService
}

// NewReviewController wires the controller to the service.
func NewReviewController(service services.ReviewService) *ReviewController {
	return &ReviewController{service: service}
}

// Queue godoc
// @Summary      Due-review queue for the session
// @Description  Cards due now under the day's caps, each carrying the four
// @Description  candidate dues so the grade buttons caption themselves.
// @Tags         reviews
// @Security     BearerAuth
// @Produce      json
// @Param        tzOffsetMin query int false "Client's negated getTimezoneOffset (minutes); defaults to UTC"
// @Param        limit query int false "Session size cap (default 20, max 50)"
// @Success      200 {object} common.ApiResponse{data=responses.ReviewQueue}
// @Failure      401 {object} common.ApiResponse
// @Failure      400 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-reviews/queue [get]
func (h *ReviewController) Queue(c *gin.Context) {
	var query struct {
		TZOffsetMin *int `form:"tzOffsetMin" binding:"omitempty,min=-840,max=840"`
		Limit       *int `form:"limit" binding:"omitempty,min=1,max=50"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	limit := common.MaxReviewQueue
	if query.Limit != nil {
		limit = *query.Limit
	}
	userID := middleware.UserID(c)
	q, err := h.service.Queue(c.Request.Context(), userID, query.TZOffsetMin, limit)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "review queue", reviewQueueDTO(q))
}

// Relearn godoc
// @Summary      Reset the chosen cards and start a scoped relearn session
// @Description  Forgets every chosen card (memory wiped, due immediately) and
// @Description  returns them as a session payload with per-grade previews.
// @Description  Bypasses the daily queue caps — the learner picked these words.
// @Tags         reviews
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body body requests.RelearnReviews true "Cards to relearn"
// @Success      200 {object} common.ApiResponse{data=responses.ReviewQueue}
// @Failure      400 {object} common.ApiResponse
// @Failure      401 {object} common.ApiResponse
// @Failure      404 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-reviews/relearn [post]
func (h *ReviewController) Relearn(c *gin.Context) {
	var req requests.RelearnReviews
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	userID := middleware.UserID(c)
	q, err := h.service.Relearn(c.Request.Context(), userID, req.ItemIDs)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "review cards relearned", reviewQueueDTO(q))
}

// Submit godoc
// @Summary      Grade one card
// @Description  Applies the FSRS rating server-side and persists the new card
// @Description  state plus the review log in one transaction.
// @Tags         reviews
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body body requests.SubmitReview true "Grade one card"
// @Success      200 {object} common.ApiResponse{data=responses.UserVocabularyState}
// @Failure      400 {object} common.ApiResponse
// @Failure      401 {object} common.ApiResponse
// @Failure      404 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-reviews [post]
func (h *ReviewController) Submit(c *gin.Context) {
	var req requests.SubmitReview
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	userID := middleware.UserID(c)
	updated, err := h.service.Grade(c.Request.Context(), userID, req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.UserVocabularyState
	_ = utils.Map(&dto, updated)
	common.OK(c, "review graded", dto)
}

// Forget godoc
// @Summary      Reset one card to a fresh new card
// @Description  The inspector's "re-learn from zero" action: memory state
// @Description  wiped, due immediately. Note and source survive.
// @Tags         reviews
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body body requests.ForgetReview true "Reset one card"
// @Success      200 {object} common.ApiResponse{data=responses.UserVocabularyState}
// @Failure      400 {object} common.ApiResponse
// @Failure      401 {object} common.ApiResponse
// @Failure      404 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-reviews/forget [post]
func (h *ReviewController) Forget(c *gin.Context) {
	var req requests.ForgetReview
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	userID := middleware.UserID(c)
	updated, err := h.service.Forget(c.Request.Context(), userID, req.ItemID)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.UserVocabularyState
	_ = utils.Map(&dto, updated)
	common.OK(c, "review forgotten", dto)
}

// Today godoc
// @Summary      Words graded within the learner's study day
// @Description  The empty session's fast-forget list, most recent grade
// @Description  first.
// @Tags         reviews
// @Security     BearerAuth
// @Produce      json
// @Param        tzOffsetMin query int false "Client's negated getTimezoneOffset (minutes); defaults to UTC"
// @Success      200 {object} common.ApiResponse{data=responses.TodayList}
// @Failure      401 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-reviews/today [get]
func (h *ReviewController) Today(c *gin.Context) {
	var query struct {
		TZOffsetMin *int `form:"tzOffsetMin" binding:"omitempty,min=-840,max=840"`
	}
	if err := c.ShouldBindQuery(&query); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	userID := middleware.UserID(c)
	rows, err := h.service.Today(c.Request.Context(), userID, query.TZOffsetMin)
	if err != nil {
		common.Fail(c, err)
		return
	}
	dto := responses.TodayList{Items: make([]responses.ReviewCard, len(rows))}
	for i, row := range rows {
		var item responses.VocabularyItem
		_ = utils.Map(&item, row.Item)
		var state responses.UserVocabularyState
		_ = utils.Map(&state, row)
		state.Item = nil
		dto.Items[i] = responses.ReviewCard{Item: &item, UserState: &state}
	}
	common.OK(c, "today's graded words", dto)
}

// ItemReviews godoc
// @Summary      One word's review history (the inspector's log)
// @Tags         reviews
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "Vocabulary item id"
// @Param        page query int false "Page number"
// @Param        pageSize query int false "Page size"
// @Success      200 {object} common.ApiResponse{data=[]responses.ReviewLog}
// @Failure      400 {object} common.ApiResponse
// @Failure      401 {object} common.ApiResponse
// @Failure      500 {object} common.ApiResponse
// @Router       /vocabulary-items/{id}/reviews [get]
func (h *ReviewController) ItemReviews(c *gin.Context) {
	itemID := c.Param("id")
	if _, err := utils.ParseUUID(itemID); err != nil {
		common.Fail(c, &common.InvalidIDError{Name: "itemId"})
		return
	}
	page, pageSize := utils.ParsePagination(c)
	userID := middleware.UserID(c)
	logs, total, err := h.service.History(c.Request.Context(), userID, itemID, pageSize, utils.Offset(page, pageSize))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto []responses.ReviewLog
	_ = utils.MapSlice(&dto, logs)
	common.Paginated(c, http.StatusText(http.StatusOK), dto, page, pageSize, total)
}

// reviewQueueDTO maps a service queue onto the wire shape once, for both the
// daily queue and the scoped relearn payload.
func reviewQueueDTO(q *services.ReviewQueue) responses.ReviewQueue {
	dto := responses.ReviewQueue{Items: make([]responses.ReviewCard, len(q.Items))}
	_ = utils.Map(&dto.Counts, &q.Counts)
	_ = utils.Map(&dto.Limits, q.Limits)
	for i, card := range q.Items {
		dto.Items[i] = *reviewCardDTO(card)
	}
	return dto
}

// reviewCardDTO maps one service aggregate onto the wire shape in a single
// utils.Map per struct, copying the previews keys explicitly (the enum key
// set has no map-mapping util).
func reviewCardDTO(card *services.ReviewCard) *responses.ReviewCard {
	dto := &responses.ReviewCard{Previews: map[string]time.Time{}}
	if card.Item != nil {
		var item responses.VocabularyItem
		_ = utils.Map(&item, card.Item)
		dto.Item = &item
	}
	if card.State != nil {
		var state responses.UserVocabularyState
		_ = utils.Map(&state, card.State)
		// The queue card already carries the item at the top level; the
		// state's joined copy would double every card's payload.
		state.Item = nil
		dto.UserState = &state
	}
	for grade, due := range card.Previews {
		dto.Previews[string(grade)] = due
	}
	return dto
}
