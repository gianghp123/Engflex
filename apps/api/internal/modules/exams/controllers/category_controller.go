package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/dtos/responses"
	"engflex-api/internal/utils"
)

// CreateCategory godoc
// @Summary Create an exam category
// @Description subType is optional and only supported for IELTS (academic or general_training).
// @Tags exams
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param body body requests.CreateCategory true "Exam category"
// @Success 201 {object} common.ApiResponse{data=responses.CategoryReference}
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 409 {object} common.ApiResponse
// @Failure 500 {object} common.ApiResponse
// @Router /exam-categories [post]
func (h *ExamController) CreateCategory(c *gin.Context) {
	var req requests.CreateCategory
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	category, err := h.catalog.CreateCategory(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.CategoryReference
	_ = utils.Map(&dto, category)
	common.Created(c, "exam category created", dto)
}

// UpdateCategory godoc
// @Summary Update an exam category
// @Description Updates title, slug (only if category has no tests), and optional IELTS subType.
// @Tags exams
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param id path string true "Category UUID"
// @Param body body requests.UpdateCategory true "Exam category update"
// @Success 200 {object} common.ApiResponse{data=responses.CategoryReference}
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Failure 409 {object} common.ApiResponse
// @Failure 500 {object} common.ApiResponse
// @Router /exam-categories/{id} [put]
func (h *ExamController) UpdateCategory(c *gin.Context) {
	var req requests.UpdateCategory
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	category, err := h.catalog.UpdateCategory(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.CategoryReference
	_ = utils.Map(&dto, category)
	common.OK(c, "exam category updated", dto)
}

// DeleteCategory godoc
// @Summary Delete an empty exam category
// @Description Rejects with 409 Conflict if the category still contains exam tests.
// @Tags exams
// @Security BearerAuth
// @Produce json
// @Param id path string true "Category UUID"
// @Success 200 {object} common.ApiResponse
// @Failure 400 {object} common.ApiResponse
// @Failure 401 {object} common.ApiResponse
// @Failure 404 {object} common.ApiResponse
// @Failure 409 {object} common.ApiResponse
// @Failure 500 {object} common.ApiResponse
// @Router /exam-categories/{id} [delete]
func (h *ExamController) DeleteCategory(c *gin.Context) {
	if err := h.catalog.DeleteCategory(c.Request.Context(), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam category deleted", nil)
}
