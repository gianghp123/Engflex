// Package videos wires the video-exercise module: exercises, their caption
// transcripts, and the content-format taxonomy. All three tables are served
// by this one module because they are one feature.
package videos

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	paymentservices "engflex-api/internal/modules/payments/services"
	"engflex-api/internal/modules/videos/controllers"
	"engflex-api/internal/modules/videos/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/voice"
	"engflex-api/internal/voice/pronunciation"
)

// RegisterRoutes mounts the video endpoints under /api/v1. sessionLimiter is
// an optional IP-keyed throttle (nil = disabled) applied BEFORE auth on the
// engine-costly pronounce route, same precedent as the lessons module.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, voiceCfg config.VoiceConfig, sessionLimiter gin.HandlerFunc) {
	premiumSvc := paymentservices.NewSubscriptionService(
		repositories.NewSubscriptionRepository(db), repositories.NewPlanRepository(db))
	exerciseSvc := services.NewVideoExerciseService(repositories.NewVideoExerciseRepository(db), premiumSvc)
	exerciseCtl := controllers.NewVideoExerciseController(exerciseSvc)

	attemptSvc := services.NewVideoAttemptService(
		repositories.NewAttemptRepository(db),
		repositories.NewVideoExerciseRepository(db),
		repositories.NewVideoTranscriptRepository(db),
		repositories.NewTransactionManager(db),
		pronunciation.NewScorer(voice.NewHTTPPronounceEngine(voiceCfg.PronounceURL, voiceCfg.PronounceTimeout)),
		premiumSvc,
	)
	attemptCtl := controllers.NewVideoAttemptController(attemptSvc)

	transcriptSvc := services.NewVideoTranscriptService(
		repositories.NewVideoTranscriptRepository(db),
		repositories.NewVideoExerciseRepository(db),
		premiumSvc,
	)
	transcriptCtl := controllers.NewVideoTranscriptController(transcriptSvc)

	categorySvc := services.NewVideoCategoryService(repositories.NewVideoCategoryRepository(db))
	categoryCtl := controllers.NewVideoCategoryController(categorySvc)

	// All three resources are 100% admin-curated (no user-owned variant like
	// vocabulary decks have), so mutations are admin-gated outright; reads
	// stay open to any authenticated user, filtered to published content by
	// the service for video-exercises (video-categories/transcripts are
	// pure taxonomy/captions with no draft concept of their own).
	e := rg.Group("/video-exercises")
	e.GET("", middleware.RequireAuth(), exerciseCtl.List)
	e.GET("/:id", middleware.RequireAuth(), exerciseCtl.GetByID)
	e.GET("/by-slug/:slug", middleware.RequireAuth(), exerciseCtl.GetBySlug)
	e.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), exerciseCtl.Create)
	e.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), exerciseCtl.Update)
	e.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), exerciseCtl.Delete)
	e.POST("/:id/attempts", middleware.RequireAuth(), attemptCtl.StartAttempt)
	e.GET("/:id/attempts/open", middleware.RequireAuth(), attemptCtl.GetOpenAttempt)
	e.PUT("/:id/attempts/:attemptId/progress", middleware.RequireAuth(), attemptCtl.SaveProgress)
	e.POST("/:id/attempts/:attemptId/complete", middleware.RequireAuth(), attemptCtl.CompleteAttempt)
	strict := []gin.HandlerFunc{}
	if sessionLimiter != nil {
		strict = append(strict, sessionLimiter)
	}
	e.POST("/:id/attempts/:attemptId/pronounce", append(strict, middleware.RequireAuth(), attemptCtl.Pronounce)...)

	t := rg.Group("/video-transcripts")
	t.GET("", middleware.RequireAuth(), transcriptCtl.List)
	t.GET("/:id", middleware.RequireAuth(), transcriptCtl.GetByID)
	t.GET("/video-exercise/:video_exercise_id", middleware.RequireAuth(), transcriptCtl.GetByVideoExerciseID)
	t.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), transcriptCtl.Create)
	t.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), transcriptCtl.Update)
	t.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), transcriptCtl.Delete)

	c := rg.Group("/video-categories")
	c.GET("", middleware.RequireAuth(), categoryCtl.List)
	c.GET("/:id", middleware.RequireAuth(), categoryCtl.GetByID)
	c.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Create)
	c.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Update)
	c.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Delete)
	c.GET("/preview", middleware.RequireAuth(), categoryCtl.ListWithPreview)
}
