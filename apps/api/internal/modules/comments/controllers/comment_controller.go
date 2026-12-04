package controllers

import (
	"context"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/directory"
	"engflex-api/internal/modules/comments/dtos/requests"
	"engflex-api/internal/modules/comments/dtos/responses"
	"engflex-api/internal/modules/comments/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

type CommentController struct {
	comments services.CommentService
	authors  *directory.Resolver
}

func NewCommentController(comments services.CommentService, authors *directory.Resolver) *CommentController {
	return &CommentController{comments: comments, authors: authors}
}

// attachAuthors resolves every distinct user id on the page in one batch,
// roots and replies together, then stamps the display fields on. A nil
// resolver or an unresolved id leaves Author nil, which the client renders
// as a fallback name — never a reason to fail the request.
func (h *CommentController) attachAuthors(ctx context.Context, items []responses.Comment) {
	if h.authors == nil || len(items) == 0 {
		return
	}
	ids := make([]string, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].UserID)
		for j := range items[i].Replies {
			ids = append(ids, items[i].Replies[j].UserID)
		}
	}

	profiles := h.authors.Resolve(ctx, ids)
	stamp := func(c *responses.Comment) {
		if p, ok := profiles[c.UserID]; ok {
			c.Author = &responses.CommentAuthor{ID: p.ID, Name: p.Name, AvatarURL: p.AvatarURL}
		}
	}
	for i := range items {
		stamp(&items[i])
		for j := range items[i].Replies {
			stamp(&items[i].Replies[j])
		}
	}
}

func commentTargetFrom(req requests.ListComments) repositories.CommentTarget {
	return repositories.CommentTarget{
		LessonID: req.LessonID, VideoExerciseID: req.VideoExerciseID,
		StoryID: req.StoryID, ExamTestID: req.ExamTestID,
	}
}

// List godoc
// @Summary      List a content item's comment thread
// @Tags         comments
// @Produce      json
// @Param        lessonId query string false "lesson id (exactly one target required)"
// @Param        videoExerciseId query string false "video exercise id (exactly one target required)"
// @Param        storyId query string false "story id (exactly one target required)"
// @Param        examTestId query string false "exam test id (exactly one target required)"
// @Param        page query int false "page number"
// @Param        pageSize query int false "page size"
// @Success      200 {object} common.ApiResponse{data=[]responses.Comment}
// @Router       /comments [get]
func (h *CommentController) List(c *gin.Context) {
	var req requests.ListComments
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	target := commentTargetFrom(req)
	if err := target.Validate(); err != nil {
		common.Fail(c, common.BadRequest("exactly one comment target is required"))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	items, total, err := h.comments.List(c.Request.Context(), target, pageSize, utils.Offset(page, pageSize))
	if err != nil {
		common.Fail(c, err)
		return
	}
	dtos := make([]responses.Comment, 0, len(items))
	_ = utils.MapSlice(&dtos, items)
	h.attachAuthors(c.Request.Context(), dtos)
	common.Paginated(c, "comments", dtos, page, pageSize, total)
}

// Create godoc
// @Summary      Post a comment or a reply
// @Tags         comments
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateComment true "comment payload"
// @Success      201 {object} common.ApiResponse{data=responses.Comment}
// @Router       /comments [post]
func (h *CommentController) Create(c *gin.Context) {
	var req requests.CreateComment
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	var target repositories.CommentTarget
	if err := utils.Map(&target, req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if err := target.Validate(); err != nil {
		common.Fail(c, common.BadRequest("exactly one comment target is required"))
		return
	}
	m, err := h.comments.Create(c.Request.Context(), middleware.UserID(c), target, req.ParentID, req.Body)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.Comment
	_ = utils.Map(&dto, m)
	common.Created(c, "comment posted", dto)
}

// Update godoc
// @Summary      Edit your own comment
// @Tags         comments
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "comment id"
// @Param        request body requests.UpdateComment true "comment payload"
// @Success      200 {object} common.ApiResponse{data=responses.Comment}
// @Router       /comments/{id} [patch]
func (h *CommentController) Update(c *gin.Context) {
	var req requests.UpdateComment
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.comments.Update(c.Request.Context(), middleware.UserID(c), c.Param("id"), req.Body)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.Comment
	_ = utils.Map(&dto, m)
	common.OK(c, "comment updated", dto)
}

// Delete godoc
// @Summary      Delete your own comment
// @Tags         comments
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "comment id"
// @Success      200 {object} common.ApiResponse
// @Router       /comments/{id} [delete]
func (h *CommentController) Delete(c *gin.Context) {
	if err := h.comments.Delete(c.Request.Context(), middleware.UserID(c), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "comment deleted", nil)
}
