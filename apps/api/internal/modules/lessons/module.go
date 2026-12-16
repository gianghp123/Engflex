// Package lessons wires the curriculum module: units on the path (sections
// derived from CEFR) and ordered activities. Lesson attempts are recorded
// here (1 attempt = 1 lesson); progress rollups stay outside. Bookmarks are
// the generic internal/modules/bookmarks module now, not lesson-local.
package lessons

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/llm"
	"engflex-api/internal/modules/lessons/controllers"
	"engflex-api/internal/modules/lessons/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/storage"
	"engflex-api/internal/voice"
	"engflex-api/internal/voice/pronunciation"
)

// RegisterRoutes mounts the lesson endpoints under /api/v1.
// sessionLimiter is an optional IP-keyed throttle (nil = disabled) applied
// BEFORE auth on the engine-costly pronounce route (conversations parity:
// limiter precedes auth because the userID is unavailable pre-auth).
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, voiceCfg config.VoiceConfig, llmCfg config.LLMConfig, media config.MediaConfig, minioCfg config.MinioConfig, sessionLimiter gin.HandlerFunc) {
	attemptRepo := repositories.NewAttemptRepository(db)
	activityRepo := repositories.NewLessonActivityRepository(db)
	lessonSvc := services.NewLessonService(
		repositories.NewLessonSectionRepository(db),
		repositories.NewLessonRepository(db),
		attemptRepo,
		activityRepo,
		repositories.NewBookmarkRepository(db),
		repositories.NewCommentRepository(db),
	)
	lessonCtl := controllers.NewLessonController(lessonSvc, media)

	activitySvc := services.NewLessonActivityService(
		activityRepo,
		pronunciation.NewScorer(voice.NewHTTPPronounceEngine(voiceCfg.PronounceURL, voiceCfg.PronounceTimeout)),
		llm.NewHTTPLLMClient(llmCfg),
		attemptRepo,
		repositories.NewAttemptActivityStateRepository(db),
		repositories.NewLessonRepository(db),
	)
	// A malformed/absent MinIO endpoint shouldn't take the rest of the
	// module down with it — only the audio upload route needs this client,
	// so a nil client there degrades to a 503, same as stories.
	storageClient, err := storage.NewClient(minioCfg)
	if err != nil {
		slog.Warn("lessons: minio client unavailable, uploads disabled", "error", err)
		storageClient = nil
	}
	activityCtl := controllers.NewLessonActivityController(activitySvc, media, storageClient)

	// Lessons/activities/sections are 100% admin-curated, so mutations are
	// admin-gated outright; reads stay open to any authenticated user,
	// filtered to published content by the service (sections have no draft
	// concept of their own, same as video/vocabulary categories).
	l := rg.Group("/lessons")
	l.GET("", middleware.RequireAuth(), lessonCtl.List)
	l.GET("/:id", middleware.RequireAuth(), lessonCtl.GetByID)
	l.GET("/by-slug/:slug", middleware.RequireAuth(), lessonCtl.GetBySlug)
	l.GET("/progress", middleware.RequireAuth(), activityCtl.ListProgress)
	l.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.Create)
	l.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.Update)
	l.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.Delete)
	l.POST("/:id/attempts", middleware.RequireAuth(), activityCtl.StartAttempt)
	l.GET("/:id/attempts", middleware.RequireAuth(), activityCtl.GetAttemptHistory)
	l.GET("/:id/attempts/open", middleware.RequireAuth(), activityCtl.GetOpenAttempt)
	l.GET("/:id/attempts/latest", middleware.RequireAuth(), activityCtl.GetLatestSummary)
	l.GET("/:id/attempts/:attemptId", middleware.RequireAuth(), activityCtl.GetAttemptSummary)
	l.PATCH("/:id/attempts/:attemptId", middleware.RequireAuth(), activityCtl.SaveCurrentActivity)

	ls := rg.Group("/lesson-sections")
	ls.GET("", middleware.RequireAuth(), lessonCtl.ListSections)
	ls.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.CreateSection)
	ls.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.UpdateSection)
	ls.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), lessonCtl.DeleteSection)

	la := rg.Group("/lesson-activities")
	la.GET("", middleware.RequireAuth(), activityCtl.List)
	la.GET("/:id", middleware.RequireAuth(), activityCtl.GetByID)
	la.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), activityCtl.Create)
	la.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), activityCtl.Update)
	la.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), activityCtl.Delete)
	la.POST("/upload", middleware.RequireAuth(), middleware.RequireAdmin(), activityCtl.Upload)
	la.POST("/:id/check", middleware.RequireAuth(), activityCtl.CheckAnswer)
	strict := []gin.HandlerFunc{}
	if sessionLimiter != nil {
		strict = append(strict, sessionLimiter)
	}
	la.POST("/:id/pronounce", append(strict, middleware.RequireAuth(), activityCtl.Pronounce)...)
	la.POST("/:id/score", append(strict, middleware.RequireAuth(), activityCtl.ScoreWriting)...)
	la.GET("/:id/attempts/:attemptId/writing", middleware.RequireAuth(), activityCtl.GetWritingState)
	la.DELETE("/attempts/:attemptId/writing", middleware.RequireAuth(), activityCtl.RedactWriting)
	la.PUT("/:id/attempts/:attemptId/state", middleware.RequireAuth(), activityCtl.SaveActivityState)

	// Targeted re-speak (minimal pairs) is practice only: no attempt row is
	// written, so it mounts under its own top-level group. A static path under
	// /lesson-activities would collide with the /:id param tree.
	pr := rg.Group("/pronunciation")
	pr.POST("/respeak", append(strict, middleware.RequireAuth(), activityCtl.Respeak)...)

	// Admin-only: full (unstripped) activity config, needed to prefill the
	// edit form — the learner-shaped GET /lesson-activities/:id strips
	// answer keys and voice ids.
	admin := rg.Group("/admin")
	admin.GET("/lesson-activities/:id", middleware.RequireAuth(), middleware.RequireAdmin(), activityCtl.AdminGetByID)
}
