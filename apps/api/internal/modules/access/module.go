// Package access wires the entitlement module: the policy decision point,
// usage metering, /premium/me, and the admin limits + usage surfaces,
// plus paid-AI orchestration.
package access

import (
	"context"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/access/controllers"
	accessservices "engflex-api/internal/modules/access/services"
	"engflex-api/internal/server/middleware"
)

// Services bundles the singletons the router hands to other modules.
type Services struct {
	Policy       *accessservices.PolicyService
	Usage        *accessservices.UsageService
	Refunds      *accessservices.RefundService
	Entitlements *accessservices.EntitlementsService
	Admin        *accessservices.AdminAccessService
	Pricing      *accessservices.PricingService
}

// NewServices builds the access singletons: one policy snapshot cache and
// one sweeper per process, shared by every consuming module.
func NewServices(db *gorm.DB, cfg config.Config) *Services {
	subscriptions := repositories.NewSubscriptionRepository(db)
	counters := repositories.NewUsageCounterRepository(db)
	limits := repositories.NewPlanFeatureLimitRepository(db)
	events := repositories.NewUsageEventRepository(db)
	creditCosts := repositories.NewActionCreditCostRepository(db)

	policy := accessservices.NewPolicyService(subscriptions, counters, limits, creditCosts, cfg.Access)
	txManager := repositories.NewTransactionManager(db)
	usage := accessservices.NewUsageService(counters, events, txManager, policy)
	refunds := accessservices.NewRefundService(
		repositories.NewCreditRefundRepository(db), events, counters, txManager, policy)
	if db != nil {
		_ = policy.SnapshotCatalog(context.Background())
		usage.StartSweeper(context.Background())
	}
	return &Services{
		Policy:       policy,
		Usage:        usage,
		Refunds:      refunds,
		Entitlements: accessservices.NewEntitlementsService(policy, events),
		Admin:        accessservices.NewAdminAccessService(limits, counters, events, creditCosts, txManager, refunds, policy),
		Pricing:      accessservices.NewPricingService(repositories.NewPlanRepository(db), policy),
	}
}

// RegisterRoutes mounts the entitlement endpoints under /api/v1.
func RegisterRoutes(rg *gin.RouterGroup, svc *Services) {
	ctl := controllers.NewEntitlementController(svc.Entitlements)
	adminCtl := controllers.NewAdminAccessController(svc.Admin)
	premium := rg.Group("/premium")
	premium.GET("/me", middleware.RequireAuth(), ctl.GetMy)
	premium.GET("/usage", middleware.RequireAuth(), ctl.GetUsage)
	rg.GET("/pricing", controllers.NewPricingController(svc.Pricing).Get)
	admin := rg.Group("/admin", middleware.RequireAuth(), middleware.RequireAdmin())
	admin.GET("/premium/limits", adminCtl.ListLimits)
	admin.PUT("/premium/limits/:planKey", adminCtl.UpdatePlanLimits)
	admin.GET("/premium/action-costs", adminCtl.ListActionCosts)
	admin.PUT("/premium/action-costs", adminCtl.UpdateActionCosts)
	admin.GET("/users/:id/usage", adminCtl.UserUsage)
	admin.POST("/users/:id/credits/refund", adminCtl.RefundUserCredits)
}
