// Package assist wires the cross-surface language helpers. Translation is the
// first one; it is deliberately not part of the vocabulary module.
package assist

import (
	"github.com/gin-gonic/gin"

	"engflex-api/config"
	"engflex-api/internal/llm"
	"engflex-api/internal/modules/assist/controllers"
	"engflex-api/internal/modules/assist/services"
	"engflex-api/internal/server/middleware"
)

// RegisterRoutes mounts /assist/* under /api/v1. limiter is an optional
// user-keyed throttle; it must sit after RequireAuth so it can see the user.
func RegisterRoutes(rg *gin.RouterGroup, llmCfg config.LLMConfig, limiter gin.HandlerFunc) {
	svc := services.NewTranslateService(llm.NewHTTPLLMClient(llmCfg))
	ctl := controllers.NewTranslateController(svc)

	g := rg.Group("/assist")
	handlers := []gin.HandlerFunc{middleware.RequireAuth()}
	if limiter != nil {
		handlers = append(handlers, limiter)
	}
	g.POST("/translate", append(handlers, ctl.Translate)...)
}
