package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

// UserVocabularyController exposes per-user word state.
type UserVocabularyController struct {
	state services.UserVocabularyService
	hub   services.VocabularyItemService
}

// NewUserVocabularyController wires the controller to the service.
func NewUserVocabularyController(state services.UserVocabularyService, hub services.VocabularyItemService) *UserVocabularyController {
	return &UserVocabularyController{state: state, hub: hub}
}

// List godoc
// @Summary      List my saved vocabulary
// @Tags         user-vocabulary
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} common.ApiResponse{data=[]responses.UserVocabularyState}
// @Router       /user-vocabulary [get]
func (h *UserVocabularyController) List(c *gin.Context) {
	page, pageSize := utils.ParsePagination(c)
	items, total, err := h.state.ListByUser(c.Request.Context(), middleware.UserID(c), pageSize, utils.Offset(page, pageSize))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dtos []responses.UserVocabularyState
	_ = utils.MapSlice(&dtos, items)
	common.Paginated(c, "user vocabulary", dtos, page, pageSize, total)
}

// Save godoc
// @Summary      Save a word to my vocabulary
// @Tags         user-vocabulary
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.SaveUserVocabulary true "save payload"
// @Success      201 {object} common.ApiResponse{data=responses.UserVocabularyState}
// @Router       /user-vocabulary [post]
func (h *UserVocabularyController) Save(c *gin.Context) {
	var req requests.SaveUserVocabulary
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.state.Save(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.UserVocabularyState
	_ = utils.Map(&dto, m)
	common.Created(c, "word saved", dto)
}

// AddWord godoc
// @Summary      Add a word to my vocabulary by content
// @Description  Find-or-create the visible dictionary entry, then enrol it. Idempotent; re-adding never rewrites the saved row.
// @Tags         user-vocabulary
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.AddUserVocabularyWord true "word payload"
// @Success      201 {object} common.ApiResponse{data=responses.VocabularyItem}
// @Router       /user-vocabulary/words [post]
func (h *UserVocabularyController) AddWord(c *gin.Context) {
	var req requests.AddUserVocabularyWord
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.hub.AddWord(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VocabularyItem
	_ = utils.Map(&dto, m)
	common.Created(c, "word added", dto)
}

// Unsave godoc
// @Summary      Remove a word from my vocabulary
// @Tags         user-vocabulary
// @Security     BearerAuth
// @Produce      json
// @Param        itemId path string true "item id"
// @Success      200 {object} common.ApiResponse
// @Router       /user-vocabulary/{itemId} [delete]
func (h *UserVocabularyController) Unsave(c *gin.Context) {
	if err := h.state.Unsave(c.Request.Context(), middleware.UserID(c), c.Param("itemId")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "word removed", nil)
}

// UpdateNote godoc
// @Summary      Update the note on a saved word
// @Tags         user-vocabulary
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        itemId path string true "item id"
// @Param        request body common.UpdateSavedNote true "note payload"
// @Success      200 {object} common.ApiResponse
// @Router       /user-vocabulary/{itemId}/note [patch]
func (h *UserVocabularyController) UpdateNote(c *gin.Context) {
	var req common.UpdateSavedNote
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if err := h.state.UpdateNote(c.Request.Context(), middleware.UserID(c), c.Param("itemId"), req.Normalized()); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "vocabulary note updated", nil)
}
