package controllers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/logger"
	attemptsresponses "engflex-api/internal/modules/attempts/dtos/responses"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/storage"
	"engflex-api/internal/utils"
	"engflex-api/internal/voice/pronunciation"
)

// maxAudioUploadBytes caps one admin-uploaded listening activity audio
// file. Same ceiling as stories' asset upload: a full narration track runs
// minutes, not seconds.
const maxAudioUploadBytes = 50 * 1024 * 1024

// LessonActivityController exposes ordered lesson parts.
type LessonActivityController struct {
	activities services.LessonActivityService
	media      config.MediaConfig
	storage    *storage.Client
}

// NewLessonActivityController wires the controller to the service. storage
// is nil-able: an absent/misconfigured MinIO endpoint only takes Upload
// down (503), not the rest of the module.
func NewLessonActivityController(activities services.LessonActivityService, media config.MediaConfig, storageClient *storage.Client) *LessonActivityController {
	return &LessonActivityController{activities: activities, media: media, storage: storageClient}
}

// List godoc
// @Summary      List activities of one lesson
// @Tags         lesson-activities
// @Security     BearerAuth
// @Produce      json
// @Param        lessonId query string true "lesson id"
// @Success      200 {object} common.ApiResponse{data=[]responses.Activity}
// @Router       /lesson-activities [get]
func (h *LessonActivityController) List(c *gin.Context) {
	var req requests.ListActivities
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	items, err := h.activities.ListByLesson(c.Request.Context(), req.LessonID)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dtos []responses.Activity
	_ = utils.MapSlice(&dtos, items)
	for i := range dtos {
		if i < len(items) {
			ApplyPayload(&dtos[i], items[i], h.media)
		}
	}
	common.OK(c, "lesson activities", dtos)
}

// GetByID godoc
// @Summary      Get one lesson activity
// @Tags         lesson-activities
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "activity id"
// @Success      200 {object} common.ApiResponse{data=responses.Activity}
// @Router       /lesson-activities/{id} [get]
func (h *LessonActivityController) GetByID(c *gin.Context) {
	m, err := h.activities.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.Activity
	_ = utils.Map(&dto, m)
	ApplyPayload(&dto, m, h.media)
	common.OK(c, "lesson activity", dto)
}

// toAdminActivity builds the admin-authoring shape: the raw config
// verbatim. Config is explicit (not blanket utils.Map) for the same reason
// as every other jsonb-backed field — datatypes.JSON implements
// sql.Scanner, which utils.Map does not reliably recurse through.
func toAdminActivity(m *models.LessonActivity) responses.AdminActivity {
	var dto responses.AdminActivity
	_ = utils.Map(&dto, m)
	dto.Config = json.RawMessage(m.Config)
	return dto
}

// AdminGetByID godoc
// @Summary      Get one lesson activity with its raw config (admin)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "activity id"
// @Success      200 {object} common.ApiResponse{data=responses.AdminActivity}
// @Router       /admin/lesson-activities/{id} [get]
func (h *LessonActivityController) AdminGetByID(c *gin.Context) {
	m, err := h.activities.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson activity", toAdminActivity(m))
}

// Create godoc
// @Summary      Add one ordered part to a lesson (admin)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateLessonActivity true "activity payload"
// @Success      201 {object} common.ApiResponse{data=responses.AdminActivity}
// @Router       /lesson-activities [post]
func (h *LessonActivityController) Create(c *gin.Context) {
	var req requests.CreateLessonActivity
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.activities.Create(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, "lesson activity created", toAdminActivity(m))
}

// Update godoc
// @Summary      Update one lesson activity (admin)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "activity id"
// @Param        request body requests.UpdateLessonActivity true "activity payload"
// @Success      200 {object} common.ApiResponse{data=responses.AdminActivity}
// @Router       /lesson-activities/{id} [put]
func (h *LessonActivityController) Update(c *gin.Context) {
	var req requests.UpdateLessonActivity
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.activities.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson activity updated", toAdminActivity(m))
}

// Delete godoc
// @Summary      Delete one lesson activity (admin)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "activity id"
// @Success      200 {object} common.ApiResponse
// @Router       /lesson-activities/{id} [delete]
func (h *LessonActivityController) Delete(c *gin.Context) {
	if err := h.activities.Delete(c.Request.Context(), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson activity deleted", nil)
}

// Upload godoc
// @Summary      Upload a listening activity's audio (admin)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        file formData file true "audio file"
// @Success      200 {object} common.ApiResponse{data=object{key=string,url=string}}
// @Router       /lesson-activities/upload [post]
func (h *LessonActivityController) Upload(c *gin.Context) {
	if h.storage == nil {
		common.Fail(c, common.New(http.StatusServiceUnavailable, "uploads are not configured"))
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, common.BadRequest("file is required"))
		return
	}
	if file.Size > maxAudioUploadBytes {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "file too large"))
		return
	}
	f, err := file.Open()
	if err != nil {
		common.Fail(c, common.BadRequest("file is required"))
		return
	}
	defer f.Close()

	ext := strings.ToLower(path.Ext(file.Filename))
	key := fmt.Sprintf("listening/%s%s", uuid.NewString(), ext)
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if err := h.storage.Upload(c.Request.Context(), "lesson-audio", key, f, file.Size, contentType); err != nil {
		logger.Report(c.Request.Context(), "lesson activity audio upload failed", common.Internal())
		common.Fail(c, common.Internal())
		return
	}
	// key is the literal audioKey value the admin pastes into the activity
	// config — the lesson-audio bucket needs no path prefix stripped by the
	// media route, unlike stories/toeic/ielts.
	common.OK(c, "uploaded", gin.H{"key": key, "url": h.media.URL(key)})
}

// CheckAnswer godoc
// @Summary      Check one reading/listening question
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "activity id"
// @Param        body body requests.CheckAnswer true "answer"
// @Success      200 {object} common.ApiResponse{data=responses.CheckResult}
// @Router       /lesson-activities/{id}/check [post]
func (h *LessonActivityController) CheckAnswer(c *gin.Context) {
	var req requests.CheckAnswer
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	res, err := h.activities.CheckAnswer(c.Request.Context(), middleware.UserID(c), c.Param("id"), req.AttemptID, req.QuestionIndex, req.Key)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "activity checked", res)
}

// Pronounce godoc
// @Summary      Score one read-aloud attempt
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        id path string true "activity id"
// @Param        itemIndex formData int true "index of the speaking item"
// @Param        audio formData file true "recorded audio"
// @Success      200 {object} common.ApiResponse{data=responses.PronunciationResult}
// @Router       /lesson-activities/{id}/pronounce [post]
func (h *LessonActivityController) Pronounce(c *gin.Context) {
	file, err := c.FormFile("audio")
	if err != nil {
		common.Fail(c, common.BadRequest("audio is required"))
		return
	}
	if file.Size > int64(pronunciation.MaxAudioBytes) {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "audio too large"))
		return
	}
	itemIndex, err := strconv.Atoi(c.PostForm("itemIndex"))
	if err != nil {
		common.Fail(c, common.BadRequest("itemIndex is required"))
		return
	}
	attemptID := c.PostForm("attemptId")
	if strings.TrimSpace(attemptID) == "" {
		common.Fail(c, common.BadRequest("attemptId is required"))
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
	res, err := h.activities.Pronounce(c.Request.Context(), middleware.UserID(c), c.Param("id"), attemptID, itemIndex, audio, file.Header.Get("Content-Type"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "pronunciation scored", res)
}

// Respeak godoc
// @Summary      Score one targeted repeat (minimal pairs)
// @Tags         pronunciation
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        expectedText formData string true "reference word or phrase"
// @Param        audio formData file true "recorded audio"
// @Success      200 {object} common.ApiResponse{data=responses.RespeakResponse}
// @Router       /pronunciation/respeak [post]
func (h *LessonActivityController) Respeak(c *gin.Context) {
	file, err := c.FormFile("audio")
	if err != nil {
		common.Fail(c, common.BadRequest("audio is required"))
		return
	}
	if file.Size > int64(pronunciation.MaxAudioBytes) {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "audio too large"))
		return
	}
	expected := strings.TrimSpace(c.PostForm("expectedText"))
	if expected == "" {
		common.Fail(c, common.BadRequest("expectedText is required"))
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
	res, err := h.activities.Respeak(c.Request.Context(), expected, audio, file.Header.Get("Content-Type"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "respeak scored", res)
}

// StartAttempt godoc
// @Summary      Open one lesson attempt
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "lesson id"
// @Success      200 {object} common.ApiResponse{data=responses.Attempt}
// @Router       /lessons/{id}/attempts [post]
func (h *LessonActivityController) StartAttempt(c *gin.Context) {
	m, err := h.activities.StartAttempt(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto attemptsresponses.Attempt
	_ = utils.Map(&dto, m)
	// datatypes.JSON does not Map into map[string]any; decode explicitly.
	_ = json.Unmarshal(m.Result, &dto.Result)
	if dto.Result == nil {
		dto.Result = map[string]any{}
	}
	common.OK(c, "attempt started", dto)
}

// GetOpenAttempt godoc
// @Summary      Open attempt with graded questions for resume
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "lesson id"
// @Success      200 {object} common.ApiResponse{data=responses.AttemptProgress}
// @Router       /lessons/{id}/attempts/open [get]
func (h *LessonActivityController) GetOpenAttempt(c *gin.Context) {
	res, err := h.activities.GetOpenProgress(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "open attempt", res)
}

// SaveCurrentActivity godoc
// @Summary      Save the resume part for one open lesson attempt
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "lesson id"
// @Param        attemptId path string true "attempt id"
// @Param        body body requests.SaveAttemptCurrentActivity true "current activity"
// @Success      200 {object} common.ApiResponse
// @Router       /lessons/{id}/attempts/{attemptId} [patch]
func (h *LessonActivityController) SaveCurrentActivity(c *gin.Context) {
	var req requests.SaveAttemptCurrentActivity
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if err := h.activities.SaveCurrentActivity(
		c.Request.Context(), middleware.UserID(c), c.Param("id"), c.Param("attemptId"), req.CurrentActivityID,
	); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "current activity saved", nil)
}

// SaveActivityState godoc
// @Summary      Replace one activity's in-flight state
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "activity id"
// @Param        attemptId path string true "attempt id"
// @Param        body body requests.SaveActivityState true "activity state"
// @Success      200 {object} common.ApiResponse
// @Router       /lesson-activities/{id}/attempts/{attemptId}/state [put]
func (h *LessonActivityController) SaveActivityState(c *gin.Context) {
	var req requests.SaveActivityState
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if err := h.activities.SaveActivityState(
		c.Request.Context(), middleware.UserID(c), c.Param("id"), c.Param("attemptId"), req.State,
	); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "activity state saved", nil)
}

// ListProgress godoc
// @Summary      Per-lesson attempt progress for the hub
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Success      200 {object} common.ApiResponse{data=[]responses.LessonProgressSummary}
// @Router       /lessons/progress [get]
func (h *LessonActivityController) ListProgress(c *gin.Context) {
	out, err := h.activities.ListProgress(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson progress", out)
}

// GetLatestSummary godoc
// @Summary      Latest completed run for the post-lesson recap
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "lesson id"
// @Success      200 {object} common.ApiResponse{data=responses.LessonRunSummary}
// @Failure      404 {object} common.ApiResponse
// @Router       /lessons/{id}/attempts/latest [get]
func (h *LessonActivityController) GetLatestSummary(c *gin.Context) {
	res, err := h.activities.GetLatestSummary(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson summary", res)
}

// GetAttemptHistory godoc
// @Summary      Lesson attempt history (open run + completed runs)
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "lesson id"
// @Success      200 {object} common.ApiResponse{data=responses.LessonAttemptHistory}
// @Router       /lessons/{id}/attempts [get]
func (h *LessonActivityController) GetAttemptHistory(c *gin.Context) {
	res, err := h.activities.GetAttemptHistory(c.Request.Context(), middleware.UserID(c), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson attempt history", res)
}

// GetAttemptSummary godoc
// @Summary      One completed lesson run recap
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "lesson id"
// @Param        attemptId path string true "attempt id"
// @Success      200 {object} common.ApiResponse{data=responses.LessonRunSummary}
// @Failure      404 {object} common.ApiResponse
// @Router       /lessons/{id}/attempts/{attemptId} [get]
func (h *LessonActivityController) GetAttemptSummary(c *gin.Context) {
	res, err := h.activities.GetAttemptSummary(
		c.Request.Context(), middleware.UserID(c), c.Param("id"), c.Param("attemptId"),
	)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "lesson attempt summary", res)
}

// ScoreWriting godoc
// @Summary      Score one writing part into the open attempt
// @Tags         lesson-activities
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "activity id"
// @Param        body body requests.ScoreWriting true "attempt and text"
// @Success      200 {object} common.ApiResponse{data=responses.WritingScoreResponse}
// @Router       /lesson-activities/{id}/score [post]
func (h *LessonActivityController) ScoreWriting(c *gin.Context) {
	var req requests.ScoreWriting
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	res, err := h.activities.ScoreWriting(c.Request.Context(), middleware.UserID(c), c.Param("id"), req.AttemptID, req.Text, req.Language)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "writing scored", res)
}

// GetWritingState godoc
// @Summary      Rehydrate one writing part (draft, latest score, try history)
// @Tags         lesson-activities
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "activity id"
// @Param        attemptId path string true "attempt id"
// @Success      200 {object} common.ApiResponse{data=responses.WritingStateResponse}
// @Router       /lesson-activities/{id}/attempts/{attemptId}/writing [get]
func (h *LessonActivityController) GetWritingState(c *gin.Context) {
	res, err := h.activities.GetWritingState(c.Request.Context(), middleware.UserID(c), c.Param("id"), c.Param("attemptId"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "writing state", res)
}

// RedactWriting godoc
// @Summary      Delete stored writing text on one attempt
// @Tags         lesson-attempts
// @Security     BearerAuth
// @Produce      json
// @Param        attemptId path string true "attempt id"
// @Success      200 {object} common.ApiResponse
// @Router       /lesson-activities/attempts/{attemptId}/writing [delete]
func (h *LessonActivityController) RedactWriting(c *gin.Context) {
	if _, err := h.activities.RedactWriting(c.Request.Context(), middleware.UserID(c), c.Param("attemptId")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "writing redacted", nil)
}
