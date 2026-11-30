package controllers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/dtos/responses"
	"engflex-api/internal/modules/exams/services"
)

// maxContentBytes caps one uploaded question document. A full TOEIC test
// is a few hundred kilobytes; this leaves generous headroom while keeping
// a runaway client from streaming a gigabyte into memory.
const maxContentBytes = 16 << 20

type AuthoringController struct {
	authoring *services.AuthoringService
}

func NewAuthoringController(authoring *services.AuthoringService) *AuthoringController {
	return &AuthoringController{authoring: authoring}
}

func toAuthoringDTO(d *services.Draft) responses.AuthoringTest {
	return responses.AuthoringTest{
		ID:              d.Test.ID,
		CategoryID:      d.Test.CategoryID,
		SourceKey:       d.Test.SourceKey,
		Slug:            d.Test.Slug,
		Title:           d.Test.Title,
		Skill:           d.Test.Skill,
		SubType:         d.Test.SubType,
		Status:          d.Test.Status,
		Origin:          d.Test.Origin,
		Content:         json.RawMessage(d.Test.Content),
		ValidationError: d.ValidationError,
		CreatedAt:       d.Test.CreatedAt,
		UpdatedAt:       d.Test.UpdatedAt,
	}
}

// bindBounded reads a size-capped JSON body. Without the cap the content
// document is an unbounded allocation driven by the request.
func bindBounded(c *gin.Context, out any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxContentBytes)
	if err := c.ShouldBindJSON(out); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			common.Fail(c, common.BadRequest("exam content is too large"))
			return false
		}
		common.Fail(c, common.BadRequest(err.Error()))
		return false
	}
	return true
}

// GetAuthoringTest godoc
// @Summary      Get a test for authoring, answer keys included
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /admin/exam-tests/{id} [get]
func (h *AuthoringController) GetAuthoringTest(c *gin.Context) {
	draft, err := h.authoring.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test", toAuthoringDTO(draft))
}

// CreateTest godoc
// @Summary      Create a draft exam test
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateExamTest true "test payload"
// @Success      201 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests [post]
func (h *AuthoringController) CreateTest(c *gin.Context) {
	var req requests.CreateExamTest
	if !bindBounded(c, &req) {
		return
	}
	draft, err := h.authoring.Create(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, "exam test created", toAuthoringDTO(draft))
}

// UpdateTest godoc
// @Summary      Replace a test's content
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "test UUID"
// @Param        request body requests.UpdateExamTest true "test payload"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id} [put]
func (h *AuthoringController) UpdateTest(c *gin.Context) {
	var req requests.UpdateExamTest
	if !bindBounded(c, &req) {
		return
	}
	draft, err := h.authoring.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test updated", toAuthoringDTO(draft))
}

// PublishTest godoc
// @Summary      Publish a test to the learner catalogue
// @Description  Rejected with 422 unless the content document passes the same validator the import scripts use.
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id}/publish [post]
func (h *AuthoringController) PublishTest(c *gin.Context) {
	draft, err := h.authoring.Publish(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test published", toAuthoringDTO(draft))
}

// UnpublishTest godoc
// @Summary      Withdraw a test from the learner catalogue
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id}/unpublish [post]
func (h *AuthoringController) UnpublishTest(c *gin.Context) {
	draft, err := h.authoring.Unpublish(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test unpublished", toAuthoringDTO(draft))
}

// DeleteTest godoc
// @Summary      Delete a test
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse
// @Router       /exam-tests/{id} [delete]
func (h *AuthoringController) DeleteTest(c *gin.Context) {
	if err := h.authoring.Delete(c.Request.Context(), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test deleted", nil)
}
