package controllers

import (
	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/bookmarks/dtos/requests"
	"engflex-api/internal/modules/bookmarks/dtos/responses"
	"engflex-api/internal/modules/bookmarks/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

type BookmarkController struct {
	bookmarks services.BookmarkService
}

func NewBookmarkController(bookmarks services.BookmarkService) *BookmarkController {
	return &BookmarkController{bookmarks: bookmarks}
}

// List godoc
// @Summary      List my bookmarks
// @Tags         bookmarks
// @Security     BearerAuth
// @Produce      json
// @Param        lessonId query string false "lesson id filter"
// @Param        videoExerciseId query string false "video exercise id filter"
// @Param        storyId query string false "story id filter"
// @Param        kind query string false "kind filter (lesson, video, story)"
// @Success      200 {object} common.ApiResponse{data=[]responses.Bookmark}
// @Router       /bookmarks [get]
func (h *BookmarkController) List(c *gin.Context) {
	var req requests.ListBookmarks
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	target := &repositories.BookmarkTarget{
		LessonID: req.LessonID, VideoExerciseID: req.VideoExerciseID, StoryID: req.StoryID,
	}
	if target.Empty() {
		target = nil
	} else if err := target.Validate(); err != nil {
		common.Fail(c, common.BadRequest("exactly one of lessonId, videoExerciseId, storyId is required"))
		return
	}
	items, err := h.bookmarks.ListByUser(c.Request.Context(), middleware.UserID(c), target, req.Kind)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dtos []responses.Bookmark
	_ = utils.MapSlice(&dtos, items)
	common.OK(c, "bookmarks", dtos)
}

// Save godoc
// @Summary      Bookmark a content item (lesson, video, story)
// @Tags         bookmarks
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.SaveBookmark true "bookmark payload"
// @Success      201 {object} common.ApiResponse{data=responses.Bookmark}
// @Router       /bookmarks [post]
func (h *BookmarkController) Save(c *gin.Context) {
	var req requests.SaveBookmark
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	isAdmin := middleware.Role(c) == enums.UserRoleAdmin
	b, err := h.bookmarks.Save(c.Request.Context(), middleware.UserID(c), req, isAdmin)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.Bookmark
	_ = utils.Map(&dto, b)
	common.Created(c, "bookmarked", dto)
}

func (h *BookmarkController) unsave(c *gin.Context, target repositories.BookmarkTarget) {
	if err := h.bookmarks.Unsave(c.Request.Context(), middleware.UserID(c), target); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "unbookmarked", nil)
}

func (h *BookmarkController) updateNote(c *gin.Context, target repositories.BookmarkTarget) {
	var req common.UpdateSavedNote
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if err := h.bookmarks.UpdateNote(c.Request.Context(), middleware.UserID(c), target, req.Normalized()); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "bookmark note updated", nil)
}

// UnsaveLesson godoc
// @Summary      Remove a lesson bookmark
// @Tags         bookmarks
// @Security     BearerAuth
// @Produce      json
// @Param        lessonId path string true "lesson id"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/lessons/{lessonId} [delete]
func (h *BookmarkController) UnsaveLesson(c *gin.Context) {
	id := c.Param("lessonId")
	h.unsave(c, repositories.BookmarkTarget{LessonID: &id})
}

// UpdateLessonNote godoc
// @Summary      Update the note on a saved lesson
// @Tags         bookmarks
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        lessonId path string true "lesson id"
// @Param        request body common.UpdateSavedNote true "note payload"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/lessons/{lessonId}/note [patch]
func (h *BookmarkController) UpdateLessonNote(c *gin.Context) {
	id := c.Param("lessonId")
	h.updateNote(c, repositories.BookmarkTarget{LessonID: &id})
}

// UnsaveVideo godoc
// @Summary      Remove a video bookmark
// @Tags         bookmarks
// @Security     BearerAuth
// @Produce      json
// @Param        videoExerciseId path string true "video exercise id"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/videos/{videoExerciseId} [delete]
func (h *BookmarkController) UnsaveVideo(c *gin.Context) {
	id := c.Param("videoExerciseId")
	h.unsave(c, repositories.BookmarkTarget{VideoExerciseID: &id})
}

// UpdateVideoNote godoc
// @Summary      Update the note on a saved video
// @Tags         bookmarks
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        videoExerciseId path string true "video exercise id"
// @Param        request body common.UpdateSavedNote true "note payload"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/videos/{videoExerciseId}/note [patch]
func (h *BookmarkController) UpdateVideoNote(c *gin.Context) {
	id := c.Param("videoExerciseId")
	h.updateNote(c, repositories.BookmarkTarget{VideoExerciseID: &id})
}

// UnsaveStory godoc
// @Summary      Remove a story bookmark
// @Tags         bookmarks
// @Security     BearerAuth
// @Produce      json
// @Param        storyId path string true "story id"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/stories/{storyId} [delete]
func (h *BookmarkController) UnsaveStory(c *gin.Context) {
	id := c.Param("storyId")
	h.unsave(c, repositories.BookmarkTarget{StoryID: &id})
}

// UpdateStoryNote godoc
// @Summary      Update the note on a saved story
// @Tags         bookmarks
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        storyId path string true "story id"
// @Param        request body common.UpdateSavedNote true "note payload"
// @Success      200 {object} common.ApiResponse
// @Router       /bookmarks/stories/{storyId}/note [patch]
func (h *BookmarkController) UpdateStoryNote(c *gin.Context) {
	id := c.Param("storyId")
	h.updateNote(c, repositories.BookmarkTarget{StoryID: &id})
}

// Library godoc
// @Summary      List saved learning content and notes
// @Tags         bookmarks
// @Security     BearerAuth
// @Produce      json
// @Param        kind query string false "kind filter (lesson, video, story, vocab)"
// @Param        q query string false "search text"
// @Param        page query int false "page number"
// @Param        pageSize query int false "page size"
// @Success      200 {object} common.ApiResponse{data=responses.SavedLibrary}
// @Router       /bookmarks/library [get]
func (h *BookmarkController) Library(c *gin.Context) {
	var req requests.ListSavedLibrary
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	isAdmin := middleware.Role(c) == enums.UserRoleAdmin
	library, total, err := h.bookmarks.Library(c.Request.Context(), middleware.UserID(c), req.Kind, req.Search, isAdmin, pageSize, utils.Offset(page, pageSize))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.SavedLibrary
	_ = utils.Map(&dto, library)
	if dto.Items == nil {
		dto.Items = []responses.SavedItem{}
	}
	common.Paginated(c, "saved library", dto, page, pageSize, total)
}
