package bookmarks

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/bookmarks/controllers"
	"engflex-api/internal/modules/bookmarks/services"
	"engflex-api/internal/server/middleware"
)

// RegisterRoutes mounts the bookmarks endpoints under /api/v1.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	repo := repositories.NewBookmarkRepository(db)
	svc := services.NewBookmarkService(repo, repositories.NewSavedItemRepository(db))
	ctl := controllers.NewBookmarkController(svc)

	g := rg.Group("/bookmarks")
	g.GET("", middleware.RequireAuth(), ctl.List)
	g.GET("/library", middleware.RequireAuth(), ctl.Library)
	g.POST("", middleware.RequireAuth(), ctl.Save)
	g.DELETE("/lessons/:lessonId", middleware.RequireAuth(), ctl.UnsaveLesson)
	g.DELETE("/videos/:videoExerciseId", middleware.RequireAuth(), ctl.UnsaveVideo)
	g.DELETE("/stories/:storyId", middleware.RequireAuth(), ctl.UnsaveStory)
	g.PATCH("/lessons/:lessonId/note", middleware.RequireAuth(), ctl.UpdateLessonNote)
	g.PATCH("/videos/:videoExerciseId/note", middleware.RequireAuth(), ctl.UpdateVideoNote)
	g.PATCH("/stories/:storyId/note", middleware.RequireAuth(), ctl.UpdateStoryNote)
}
