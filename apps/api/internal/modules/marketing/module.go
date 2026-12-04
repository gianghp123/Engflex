// Package marketing mounts the public, anonymous marketing read models.
package marketing

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/marketing/controllers"
	"engflex-api/internal/modules/marketing/services"
)

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := services.NewLandingService(
		repositories.NewLessonSectionRepository(db),
		repositories.NewLessonActivityRepository(db),
		repositories.NewScenarioTopicRepository(db),
		repositories.NewScenarioRepository(db),
	)
	ctl := controllers.NewLandingController(svc)
	rg.GET("/marketing/landing", ctl.Get)
}
