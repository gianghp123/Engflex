// Package chat wires the community room: an SSE stream for live delivery
// plus ordinary endpoints for posting and for scrolling back through
// history.
package chat

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	chatbroker "engflex-api/internal/chat"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/directory"
	"engflex-api/internal/modules/chat/controllers"
	"engflex-api/internal/modules/chat/services"
	"engflex-api/internal/server/middleware"
)

// RegisterRoutes mounts /chat/* under /api/v1 and returns the warm hook.
//
// Nothing here touches the database — the route tests build the router with
// a nil *gorm.DB, so the first query must not happen until main calls the
// returned Warm. It is a no-op when db is nil for the same reason.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, broker chatbroker.Broker, authors *directory.Resolver, limiter gin.HandlerFunc) func(context.Context) error {
	repo := repositories.NewChatMessageRepository(db)
	svc := services.NewChatService(repo, broker)
	ctl := controllers.NewChatController(svc, broker, authors)

	g := rg.Group("/chat")
	g.GET("/stream", middleware.RequireAuth(), ctl.Stream)
	g.GET("/messages", middleware.RequireAuth(), ctl.History)

	// The limiter is user-keyed, so it has to sit after RequireAuth or
	// every caller would fall back to the shared IP bucket.
	send := []gin.HandlerFunc{middleware.RequireAuth()}
	if limiter != nil {
		send = append(send, limiter)
	}
	g.POST("/messages", append(send, ctl.Send)...)

	if db == nil {
		return func(context.Context) error { return nil }
	}
	return svc.Warm
}
