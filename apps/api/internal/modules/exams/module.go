package exams

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/llm"
	"engflex-api/internal/modules/access"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/modules/exams/controllers"
	"engflex-api/internal/modules/exams/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/storage"
)

func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, llmCfg config.LLMConfig, minioCfg config.MinioConfig, accessSvc *access.Services) {
	categories := repositories.NewExamCategoryRepository(db)
	tests := repositories.NewExamTestRepository(db)
	attempts := repositories.NewAttemptRepository(db)
	ctl := controllers.NewExamController(services.NewCatalogService(categories, tests, repositories.NewCommentRepository(db)), services.NewAttemptService(attempts, tests, repositories.NewTransactionManager(db)), accessCosts(accessSvc))
	storageClient, err := storage.NewClient(minioCfg)
	if err != nil {
		slog.Warn("exams: minio client unavailable, uploads disabled", "error", err)
		storageClient = nil
	}
	authoringCtl := controllers.NewAuthoringController(services.NewAuthoringService(categories, tests, attempts), storageClient)
	admin := []gin.HandlerFunc{middleware.RequireAuth(), middleware.RequireAdmin()}
	rg.GET("/exam-categories", middleware.RequireAuth(), ctl.ListCategories)
	// Admin-gated: creating a category shapes the public catalogue, and
	// this route shipped with RequireAuth alone, so any signed-in learner
	// could add one.
	rg.POST("/exam-categories", append(admin, ctl.CreateCategory)...)
	rg.PUT("/exam-categories/:id", append(admin, ctl.UpdateCategory)...)
	rg.DELETE("/exam-categories/:id", append(admin, ctl.DeleteCategory)...)
	rg.GET("/exam-categories/:categoryId/tests", middleware.RequireAuth(), ctl.ListTests)
	rg.POST("/exam-tests/upload", append(admin, authoringCtl.UploadMedia)...)
	rg.POST("/exam-tests/import-toeic-local", append(admin, authoringCtl.ImportTOEICLocal)...)
	rg.GET("/exam-tests/:id", middleware.RequireAuth(), ctl.GetTest)
	rg.GET("/exam-tests/by-slug/:slug", middleware.RequireAuth(), ctl.GetTestBySlug)
	rg.POST("/exam-tests/:id/attempts", middleware.RequireAuth(), ctl.Start)
	rg.GET("/exam-attempts", middleware.RequireAuth(), ctl.ListAttempts)
	rg.GET("/exam-attempts/statistics", middleware.RequireAuth(), ctl.Statistics)
	rg.POST("/exam-attempts/:id/cancel", middleware.RequireAuth(), ctl.CancelAttempt)
	rg.PATCH("/exam-attempts/:id", middleware.RequireAuth(), ctl.PatchAttempt)
	rg.GET("/exam-attempts/:id", middleware.RequireAuth(), ctl.GetAttempt)

	// Authoring. The raw-content read lives under /admin because the
	// learner-facing GET /exam-tests/:id deliberately strips answer keys;
	// widening that one would leak the exam. Admin listings are also
	// separate routes so drafts never appear in the learner catalogue,
	// even when an admin account opens it.
	rg.GET("/admin/exam-categories", append(admin, ctl.AdminListCategories)...)
	rg.GET("/admin/exam-categories/:categoryId/tests", append(admin, ctl.AdminListTests)...)
	rg.GET("/admin/exam-tests/:id", append(admin, authoringCtl.GetAuthoringTest)...)
	rg.POST("/exam-tests", append(admin, authoringCtl.CreateTest)...)
	rg.PUT("/exam-tests/:id", append(admin, authoringCtl.UpdateTest)...)
	rg.DELETE("/exam-tests/:id", append(admin, authoringCtl.DeleteTest)...)
	rg.POST("/exam-tests/:id/publish", append(admin, authoringCtl.PublishTest)...)
	rg.POST("/exam-tests/:id/unpublish", append(admin, authoringCtl.UnpublishTest)...)

	aiReviews := accessservices.NewAIReviewService(
		attempts, tests, repositories.NewAIOutputRepository(db),
		llm.NewHTTPLLMClient(llmCfg), accessPolicy(accessSvc), accessUsage(accessSvc),
		repositories.NewTransactionManager(db),
	)
	aiCtl := controllers.NewAIReviewController(aiReviews)
	rg.POST("/exam-attempts/:id/ai-review", middleware.RequireAuth(), aiCtl.GenerateExamReview)
	rg.GET("/exam-attempts/:id/ai-review", middleware.RequireAuth(), aiCtl.GetExamReview)
	rg.POST("/exam-attempts/:id/study-plan", middleware.RequireAuth(), aiCtl.GenerateStudyPlan)
	rg.GET("/exam-attempts/:id/study-plan", middleware.RequireAuth(), aiCtl.GetStudyPlan)
}

// accessCosts returns the snapshot-backed cost reader, defaulting to the
// code fallback when the access bundle is nil (route-table tests).
func accessCosts(accessSvc *access.Services) accessservices.CreditCostReader {
	if accessSvc == nil {
		return accessservices.DefaultCreditCostReader{}
	}
	return accessSvc.Policy
}

// accessPolicy returns the policy decider, tolerating a nil bundle in
// route-table tests that never serve traffic through the AI routes.
func accessPolicy(accessSvc *access.Services) accessservices.PolicyDecider {
	if accessSvc == nil {
		return nil
	}
	return accessSvc.Policy
}

// accessUsage returns the usage meter, tolerating a nil bundle as above.
func accessUsage(accessSvc *access.Services) accessservices.UsageMeter {
	if accessSvc == nil {
		return nil
	}
	return accessSvc.Usage
}
