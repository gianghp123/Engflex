// Package payments wires the SePay checkout/webhook endpoints, the admin
// premium console (plan pricing, feature registry, all-user subscriptions
// view), and the subscription service other modules (e.g. users) pull
// premium status from.
package payments

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/payments/controllers"
	"engflex-api/internal/modules/payments/services"
	"engflex-api/internal/server/middleware"
)

// RegisterRoutes mounts /payments/sepay/* and /admin/premium/* under
// /api/v1. Checkout requires auth (learner-initiated); webhook is public —
// its security is the Authorization header SePay signs alone, since no
// Clerk token exists on a server-to-server call. Every /admin/premium/*
// route is admin-gated outright. limits fills the pricing-table entitlement
// summary; nil keeps the service catalog-only. The caller's own premium
// view lives in the access module (GET /premium/me) — this module no
// longer mounts that path.
func RegisterRoutes(rg *gin.RouterGroup, db *gorm.DB, limits services.PlanLimitsReader, sepayCfg config.SepayConfig) {
	subRepo := repositories.NewSubscriptionRepository(db)
	txnRepo := repositories.NewPaymentTransactionRepository(db)
	planRepo := repositories.NewPlanRepository(db)
	featureRepo := repositories.NewPremiumFeatureRepository(db)

	subSvc := services.NewSubscriptionService(subRepo, planRepo, repositories.NewTransactionManager(db), txnRepo)
	planSvc := services.NewPlanServiceWithLimits(planRepo, limits)
	featureSvc := services.NewPremiumFeatureService(featureRepo)
	sepaySvc := services.NewSepayService(services.SepayConfig{
		APIKey:        sepayCfg.APIKey,
		WebhookSecret: sepayCfg.WebhookSecret,
		BaseURL:       sepayCfg.BaseURL,
		BankAccount:   sepayCfg.BankAccount,
		BankName:      sepayCfg.BankName,
		AccountHolder: sepayCfg.AccountHolder,
	}, db, subRepo, txnRepo, planRepo)

	paymentCtl := controllers.NewPaymentController(sepaySvc)
	planCtl := controllers.NewPlanController(planSvc)
	featureCtl := controllers.NewPremiumFeatureController(featureSvc)
	subAdminCtl := controllers.NewSubscriptionAdminController(subSvc)

	if db != nil {
		// One sweeper per process, like the access module's usage sweeper;
		// RegisterRoutes runs exactly once at boot.
		services.StartSubscriptionSweeper(context.Background(), subRepo)
	}

	sp := rg.Group("/payments/sepay")
	sp.POST("/checkout", middleware.RequireAuth(), paymentCtl.SepayCheckout)
	sp.POST("/webhook", paymentCtl.SepayWebhook)
	sp.GET("/status/:reference", middleware.RequireAuth(), paymentCtl.SepayStatus)

	// GET /premium/me is mounted by the access module.
	admin := rg.Group("/admin/premium", middleware.RequireAuth(), middleware.RequireAdmin())
	admin.GET("/plans", planCtl.List)
	admin.PUT("/plans/:plan", planCtl.Update)
	admin.GET("/features", featureCtl.List)
	admin.POST("/features", featureCtl.Create)
	admin.PUT("/features/:id", featureCtl.Update)
	admin.DELETE("/features/:id", featureCtl.Delete)
	admin.GET("/subscriptions", subAdminCtl.List)
}
