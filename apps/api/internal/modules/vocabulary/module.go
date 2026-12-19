// Package vocabulary wires the vocabulary module: the shared dictionary,
// user flashcard decks and their rows, the deck taxonomy, and per-user word
// state. All five tables are served by this one module because they are one
// feature.
package vocabulary

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/dictionary"
	"engflex-api/internal/llm"
	"engflex-api/internal/modules/vocabulary/controllers"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/storage"
	"engflex-api/internal/voice"
)

// RegisterRoutes mounts the vocabulary endpoints under /api/v1.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, llmCfg config.LLMConfig, voiceCfg config.VoiceConfig, minioCfg config.MinioConfig, generateLimiter gin.HandlerFunc, dictClient dictionary.Client, ipaLimiter gin.HandlerFunc) {
	categorySvc := services.NewVocabularyCategoryService(repositories.NewVocabularyCategoryRepository(db), repositories.NewVocabularyDeckRepository(db))
	categoryCtl := controllers.NewVocabularyCategoryController(categorySvc)

	deckSvc := services.NewVocabularyDeckService(repositories.NewVocabularyDeckRepository(db), repositories.NewVocabularyDeckItemRepository(db))
	deckCtl := controllers.NewVocabularyDeckController(deckSvc)

	itemSvc := services.NewVocabularyDeckItemService(repositories.NewVocabularyDeckItemRepository(db), repositories.NewVocabularyDeckRepository(db))
	itemCtl := controllers.NewVocabularyDeckItemController(itemSvc)

	itemRepo := repositories.NewVocabularyItemRepository(db)
	userRepo := repositories.NewUserVocabularyRepository(db)
	dictSvc := services.NewVocabularyItemService(itemRepo, userRepo)
	audioStore, err := storage.NewClient(minioCfg)
	if err != nil {
		slog.Warn("vocabulary: word audio caching disabled", "error", err)
		audioStore = nil
	}
	audioSvc := services.NewWordAudioService(itemRepo, voice.NewHTTPTTSClient(voiceCfg.PronounceURL, voiceCfg.PronounceTimeout), audioStore)
	dictCtl := controllers.NewVocabularyItemController(dictSvc, audioSvc)

	ipaSvc := services.NewVocabularyIPAService(itemRepo, dictClient)
	ipaCtl := controllers.NewVocabularyIPAController(ipaSvc)

	draftSvc := services.NewVocabularyWordDraftService(llm.NewHTTPLLMClient(llmCfg), dictSvc)
	draftCtl := controllers.NewVocabularyWordDraftController(draftSvc)

	stateSvc := services.NewUserVocabularyService(userRepo, itemRepo)
	stateCtl := controllers.NewUserVocabularyController(stateSvc, dictSvc)

	logRepo := repositories.NewVocabularyReviewLogRepository(db)
	settingsRepo := repositories.NewUserSettingsRepository(db)
	reviewSvc := services.NewReviewService(userRepo, logRepo, settingsRepo)
	reviewCtl := controllers.NewReviewController(reviewSvc)

	c := rg.Group("/vocabulary-categories")
	c.GET("", middleware.RequireAuth(), categoryCtl.List)
	c.GET("/:id", middleware.RequireAuth(), categoryCtl.GetByID)
	// Categories are shared taxonomy, not owned content, so admin-only
	// (unlike decks/items, there's no "owner" to fall back to).
	c.POST("", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Create)
	c.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Update)
	c.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), categoryCtl.Delete)

	d := rg.Group("/vocabulary-decks")
	d.GET("", middleware.RequireAuth(), deckCtl.List)
	d.GET("/:id", middleware.RequireAuth(), deckCtl.GetByID)
	d.POST("", middleware.RequireAuth(), deckCtl.Create)
	// Update/Delete serve both owners (their own deck) and admins (system
	// decks) — the service enforces which, so no RequireAdmin here.
	d.PUT("/:id", middleware.RequireAuth(), deckCtl.Update)
	d.DELETE("/:id", middleware.RequireAuth(), deckCtl.Delete)

	i := rg.Group("/vocabulary-deck-items")
	i.GET("", middleware.RequireAuth(), itemCtl.List)
	i.GET("/:id", middleware.RequireAuth(), itemCtl.GetByID)
	i.POST("", middleware.RequireAuth(), itemCtl.Create)
	i.PUT("/:id", middleware.RequireAuth(), itemCtl.Update)
	i.DELETE("/:id", middleware.RequireAuth(), itemCtl.Delete)

	v := rg.Group("/vocabulary-items")
	v.GET("", middleware.RequireAuth(), dictCtl.List)
	v.GET("/lookup", middleware.RequireAuth(), dictCtl.Lookup)
	ipaHandlers := []gin.HandlerFunc{middleware.RequireAuth()}
	if ipaLimiter != nil {
		ipaHandlers = append(ipaHandlers, ipaLimiter)
	}
	ipaHandlers = append(ipaHandlers, ipaCtl.Get)
	v.GET("/ipa", ipaHandlers...)
	v.GET("/:id/audio", middleware.RequireAuth(), dictCtl.Audio)
	v.POST("/word-audio", middleware.RequireAuth(), dictCtl.WordAudio)
	// The inspector's review history for one word (the caller's own grades).
	v.GET("/:id/reviews", middleware.RequireAuth(), reviewCtl.ItemReviews)
	v.GET("/:id", middleware.RequireAuth(), dictCtl.GetByID)
	v.POST("", middleware.RequireAuth(), dictCtl.Create)
	generate := []gin.HandlerFunc{middleware.RequireAuth()}
	if generateLimiter != nil {
		generate = append(generate, generateLimiter)
	}
	v.POST("/generate", append(generate, draftCtl.GenerateWordDraft)...)
	// Update/Delete only ever touch admin-curated entries (service-enforced:
	// CreatedByUserID must be nil), so these are admin-gated outright.
	v.PUT("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), dictCtl.Update)
	v.DELETE("/:id", middleware.RequireAuth(), middleware.RequireAdmin(), dictCtl.Delete)

	u := rg.Group("/user-vocabulary")
	u.GET("", middleware.RequireAuth(), stateCtl.List)
	u.POST("", middleware.RequireAuth(), stateCtl.Save)
	u.POST("/words", middleware.RequireAuth(), stateCtl.AddWord)
	u.PATCH("/:itemId/note", middleware.RequireAuth(), stateCtl.UpdateNote)
	u.DELETE("/:itemId", middleware.RequireAuth(), stateCtl.Unsave)

	// The FSRS review loop: a read-only queue and one grading mutation.
	// Grading is the only place user_vocabulary's schedule advances.
	rv := rg.Group("/vocabulary-reviews")
	rv.GET("/queue", middleware.RequireAuth(), reviewCtl.Queue)
	rv.POST("", middleware.RequireAuth(), reviewCtl.Submit)
	rv.POST("/forget", middleware.RequireAuth(), reviewCtl.Forget)
	rv.POST("/relearn", middleware.RequireAuth(), reviewCtl.Relearn)
	rv.GET("/today", middleware.RequireAuth(), reviewCtl.Today)

	admin := rg.Group("/admin")
	admin.POST("/vocabulary-decks", middleware.RequireAuth(), middleware.RequireAdmin(), deckCtl.CreateSystemDeck)
	admin.POST("/vocabulary-items", middleware.RequireAuth(), middleware.RequireAdmin(), dictCtl.CreateSystemEntry)
}
