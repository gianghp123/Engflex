package services

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"time"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/access/dtos/requests"
	"engflex-api/internal/modules/access/dtos/responses"
)

// SnapshotRefresher invalidates the writer's policy snapshot after an
// admin edit (spec §5.6): other replicas converge on the 30s TTL.
type SnapshotRefresher interface {
	SnapshotCatalog(ctx context.Context) error
}

// CreditRefundPolicy supplies the plan and current period needed to return
// credits to a user without relying on a session ledger entry.
type CreditRefundPolicy interface {
	SnapshotRefresher
	Principal(ctx context.Context, userID string, isAdmin bool) (Principal, error)
	LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]Limit, error)
	PeriodKey(period enums.UsagePeriod, now time.Time) string
}

// AdminAccessService serves the admin limits and usage surfaces.
type AdminAccessService struct {
	limits   repositories.PlanFeatureLimitRepository
	counters repositories.UsageCounterRepository
	events   repositories.UsageEventRepository
	costs    repositories.ActionCreditCostRepository
	tx       repositories.TransactionManager
	policy   CreditRefundPolicy
}

// NewAdminAccessService builds the admin service.
func NewAdminAccessService(limits repositories.PlanFeatureLimitRepository, counters repositories.UsageCounterRepository, events repositories.UsageEventRepository, costs repositories.ActionCreditCostRepository, tx repositories.TransactionManager, policy CreditRefundPolicy) *AdminAccessService {
	return &AdminAccessService{limits: limits, counters: counters, events: events, costs: costs, tx: tx, policy: policy}
}

// ListLimits returns the whole catalog for the admin table.
func (s *AdminAccessService) ListLimits(ctx context.Context) ([]*models.PlanFeatureLimit, error) {
	rows, err := s.limits.ListAll(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "plan limits")
		logger.Report(ctx, "admin list limits failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "admin limits listed", "rows", len(rows))
	return rows, nil
}

// UpdatePlanLimits validates and batch-upserts one plan's limits, then
// invalidates this process's snapshot immediately.
func (s *AdminAccessService) UpdatePlanLimits(ctx context.Context, plan enums.PlanKey, req requests.UpdatePlanLimits) error {
	if !validPlanKey(plan) {
		return common.BadRequest("unknown plan")
	}
	rows := make([]*models.PlanFeatureLimit, 0, len(req.Counters))
	seen := map[enums.CounterKind]bool{}
	for _, c := range req.Counters {
		if seen[c.CounterKey] {
			return common.UnprocessableEntity("duplicate counter in request")
		}
		seen[c.CounterKey] = true
		rows = append(rows, &models.PlanFeatureLimit{
			PlanKey:    plan,
			CounterKey: c.CounterKey,
			IsEnabled:  c.IsEnabled,
			LimitValue: c.LimitValue,
			Period:     c.Period,
		})
	}
	if len(rows) == 0 {
		return common.BadRequest("counters are required")
	}
	if err := s.limits.UpsertBatch(ctx, rows); err != nil {
		appErr := common.FromDBError(err, "plan limits")
		logger.Report(ctx, "admin update limits failed", appErr, "plan", string(plan))
		return appErr
	}
	if err := s.policy.SnapshotCatalog(ctx); err != nil {
		// The write landed; snapshot refresh is best-effort (TTL converges).
		slog.WarnContext(ctx, "snapshot refresh after admin edit failed", "plan", string(plan))
	}
	slog.InfoContext(ctx, "admin limits updated", "plan", string(plan), "rows", len(rows))
	return nil
}

// UserUsage returns a user's counters and recent usage events (spec §8.6).
func (s *AdminAccessService) UserUsage(ctx context.Context, userID string) (*responses.UserUsage, error) {
	counters, err := s.counters.ListByUser(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "usage counters")
		logger.Report(ctx, "admin usage read failed", appErr, "userID", userID)
		return nil, appErr
	}
	events, err := s.events.ListByUser(ctx, userID, 50)
	if err != nil {
		appErr := common.FromDBError(err, "usage events")
		logger.Report(ctx, "admin events read failed", appErr, "userID", userID)
		return nil, appErr
	}
	out := &responses.UserUsage{Counters: counters, Events: events}
	slog.InfoContext(ctx, "admin usage listed", "userID", userID, "counters", len(counters), "events", len(events))
	return out, nil
}

// RefundUserCredits returns up to req.Amount used AI credits to the target
// user's current period, without looking up a conversation or usage event.
// Returns the number of credits actually returned (clamped to used).
func (s *AdminAccessService) RefundUserCredits(ctx context.Context, adminUserID, userID string, req requests.RefundUserCredits) (int, error) {
	if req.Amount <= 0 {
		return 0, common.BadRequest("amount must be positive")
	}
	if strings.TrimSpace(req.Reason) == "" {
		return 0, common.BadRequest("reason is required")
	}
	if s.policy == nil || s.counters == nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "admin credit refund miswired", appErr, "userID", userID)
		return 0, appErr
	}
	p, err := s.policy.Principal(ctx, userID, false)
	if err != nil {
		appErr := common.FromDBError(err, "user")
		logger.Report(ctx, "admin credit refund principal failed", appErr, "userID", userID)
		return 0, appErr
	}
	limits, err := s.policy.LimitsForPlan(ctx, p.Plan)
	if err != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "admin credit refund limits failed", appErr, "userID", userID)
		return 0, appErr
	}
	limit := limits[enums.CounterKindAICredit]
	if limit.Period == "" {
		limit.Period = enums.UsagePeriodMonth
	}
	periodKey := s.policy.PeriodKey(limit.Period, time.Now().UTC())
	refunded, err := s.counters.RefundUpTo(ctx, userID, enums.CounterKindAICredit, periodKey, req.Amount)
	if err != nil {
		appErr := common.FromDBError(err, "usage counters")
		logger.Report(ctx, "admin credit refund failed", appErr, "userID", userID, "periodKey", periodKey)
		return 0, appErr
	}
	slog.InfoContext(ctx, "admin credits refunded to user",
		"userID", userID, "adminID", adminUserID, "requested", req.Amount,
		"refunded", refunded, "periodKey", periodKey, "reason", req.Reason)
	return refunded, nil
}

func validPlanKey(plan enums.PlanKey) bool {
	switch plan {
	case enums.PlanKeyFree, enums.PlanKey1M, enums.PlanKey3M, enums.PlanKey12M:
		return true
	default:
		return false
	}
}

// ListActionCosts returns the admin-editable per-action credit prices in the
// fixed paid-action order.
func (s *AdminAccessService) ListActionCosts(ctx context.Context) ([]*models.ActionCreditCost, error) {
	rows, err := s.costs.List(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "action costs")
		logger.Report(ctx, "admin list action costs failed", appErr)
		return nil, appErr
	}
	order := map[enums.AccessAction]int{
		enums.AccessActionFreeTalkStart: 0,
		enums.AccessActionScenarioStart: 1,
		enums.AccessActionExamReview:    2,
		enums.AccessActionStudyPlan:     3,
	}
	sort.SliceStable(rows, func(i, j int) bool { return order[rows[i].Action] < order[rows[j].Action] })
	slog.InfoContext(ctx, "admin action costs listed", "rows", len(rows))
	return rows, nil
}

// UpdateActionCosts validates and batch-upserts all paid action costs, then
// invalidates this process's snapshot immediately.
func (s *AdminAccessService) UpdateActionCosts(ctx context.Context, actor string, req requests.UpdateActionCosts) error {
	rows := make([]*models.ActionCreditCost, 0, len(req.Costs))
	seen := map[enums.AccessAction]bool{}
	for _, c := range req.Costs {
		if _, ok := defaultCreditCosts[Action(c.Action)]; !ok {
			return common.UnprocessableEntity("unknown or free action")
		}
		if c.Credits < 0 || c.Credits > common.MaxPlanLimitValue {
			return common.BadRequest("credits out of range")
		}
		if seen[c.Action] {
			return common.UnprocessableEntity("duplicate action in request")
		}
		seen[c.Action] = true
		rows = append(rows, &models.ActionCreditCost{Action: c.Action, Credits: c.Credits, UpdatedBy: actor})
	}
	if len(rows) != len(paidActions) {
		return common.BadRequest("all paid action costs are required")
	}
	if err := s.costs.UpsertBatch(ctx, rows); err != nil {
		appErr := common.FromDBError(err, "action costs")
		logger.Report(ctx, "admin update action costs failed", appErr, "actor", actor)
		return appErr
	}
	if err := s.policy.SnapshotCatalog(ctx); err != nil {
		slog.WarnContext(ctx, "snapshot refresh after action cost edit failed", "actor", actor)
	}
	slog.InfoContext(ctx, "admin action costs updated", "actor", actor, "rows", len(rows))
	return nil
}
