package controllers

import (
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/modules/wordgame/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/voice/pronunciation"
)

// WordGameController exposes the word-game map, chapters and attempts.
type WordGameController struct {
	service services.WordGameService
}

func NewWordGameController(service services.WordGameService) *WordGameController {
	return &WordGameController{service: service}
}

func parseChapterOrder(c *gin.Context) (int, bool) {
	order, err := strconv.Atoi(c.Param("order"))
	if err != nil || order < 1 {
		common.Fail(c, common.BadRequest("invalid chapter order"))
		return 0, false
	}
	return order, true
}

// Map godoc
// @Summary      Word game map (worlds + passed progress)
// @Tags         word-game
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} common.ApiResponse
// @Router       /word-game/map [get]
func (h *WordGameController) Map(c *gin.Context) {
	res, err := h.service.Map(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "word game map", res)
}

// World godoc
// @Summary      Word game world chapters
// @Tags         word-game
// @Security     BearerAuth
// @Produce      json
// @Param        world path int true "world number"
// @Success      200 {object} common.ApiResponse
// @Router       /word-game/worlds/{world} [get]
func (h *WordGameController) World(c *gin.Context) {
	world, err := strconv.Atoi(c.Param("world"))
	if err != nil || world < 1 {
		common.Fail(c, common.BadRequest("invalid world"))
		return
	}
	res, err := h.service.World(c.Request.Context(), world)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "word game world", res)
}

// Chapter godoc
// @Summary      Word game chapter detail
// @Tags         word-game
// @Security     BearerAuth
// @Produce      json
// @Param        order path int true "chapter order"
// @Success      200 {object} common.ApiResponse
// @Router       /word-game/chapters/{order} [get]
func (h *WordGameController) Chapter(c *gin.Context) {
	order, ok := parseChapterOrder(c)
	if !ok {
		return
	}
	res, err := h.service.Chapter(c.Request.Context(), middleware.UserID(c), order)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "word game chapter", res)
}

// Attempt godoc
// @Summary      Score one word-game attempt
// @Tags         word-game
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        order path int true "chapter order"
// @Param        audio formData file true "recorded audio"
// @Success      200 {object} common.ApiResponse
// @Router       /word-game/chapters/{order}/attempts [post]
func (h *WordGameController) Attempt(c *gin.Context) {
	order, ok := parseChapterOrder(c)
	if !ok {
		return
	}
	file, err := c.FormFile("audio")
	if err != nil {
		common.Fail(c, common.BadRequest("audio is required"))
		return
	}
	if file.Size > int64(pronunciation.MaxAudioBytes) {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "audio too large"))
		return
	}
	f, err := file.Open()
	if err != nil {
		common.Fail(c, common.BadRequest("audio is required"))
		return
	}
	defer f.Close()
	audio, err := io.ReadAll(io.LimitReader(f, int64(pronunciation.MaxAudioBytes)+1))
	if err != nil {
		common.Fail(c, common.BadRequest("audio is required"))
		return
	}
	if len(audio) > pronunciation.MaxAudioBytes {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "audio too large"))
		return
	}
	res, err := h.service.Attempt(c.Request.Context(), middleware.UserID(c), order, audio, file.Header.Get("Content-Type"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "attempt scored", res)
}
