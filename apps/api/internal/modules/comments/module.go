// Package comments wires the discussion thread that hangs off any
// commentable item — exam tests today, lessons/videos/stories by passing a
// different explicit target.
package comments

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/internal/database/repositories"
	"engflex-api/internal/directory"
	"engflex-api/internal/modules/comments/controllers"
	"engflex-api/internal/modules/comments/services"
	"engflex-api/internal/server/middleware"
)

// RegisterRoutes mounts the comments endpoints under /api/v1. Reading a
// thread is public — the content pages that host it are already gated, and
// a signed-out visitor seeing the discussion is the point. Writing is not.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, authors *directory.Resolver) {
	repo := repositories.NewCommentRepository(db)
	svc := services.NewCommentService(repo, repositories.NewExamTestRepository(db))
	ctl := controllers.NewCommentController(svc, authors)

	g := rg.Group("/comments")
	g.GET("", ctl.List)
	g.POST("", middleware.RequireAuth(), ctl.Create)
	g.PATCH("/:id", middleware.RequireAuth(), ctl.Update)
	g.DELETE("/:id", middleware.RequireAuth(), ctl.Delete)
}
