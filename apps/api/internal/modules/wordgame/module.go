// Package wordgame wires the word-by-word pronunciation game: seeded chapter
// content, per-user progress (runs, stars, sequential unlock) and the
// server-authoritative attempt endpoint over the shared pronunciation scorer.
package wordgame

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/wordgame/controllers"
	"engflex-api/internal/modules/wordgame/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/voice/pronunciation"
)

// RegisterRoutes mounts /api/v1/word-game. scorer and guard are the shared
// instances constructed in server.New (same guard as lessons pronounce).
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, scorer pronunciation.Scorer, guard *pronunciation.InflightGuard, sessionLimiter gin.HandlerFunc) {
	svc := services.NewWordGameService(
		repositories.NewWordGameChapterRepository(db),
		repositories.NewWordGameProgressRepository(db),
		scorer,
		guard,
		repositories.NewTransactionManager(db),
	)
	ctl := controllers.NewWordGameController(svc)

	wg := rg.Group("/word-game")
	wg.GET("/map", middleware.RequireAuth(), ctl.Map)
	wg.GET("/worlds/:world", middleware.RequireAuth(), ctl.World)
	wg.GET("/chapters/:order", middleware.RequireAuth(), ctl.Chapter)

	strict := []gin.HandlerFunc{}
	if sessionLimiter != nil {
		strict = append(strict, sessionLimiter)
	}
	wg.POST("/chapters/:order/attempts", append(strict, middleware.RequireAuth(), ctl.Attempt)...)
}
