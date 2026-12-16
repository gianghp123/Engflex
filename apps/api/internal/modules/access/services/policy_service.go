package services

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"engflex-api/config"
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
)

// SubscriptionPlanSource is the narrow payments boundary (spec §5.2): the
// access module never imports the payments module; the subscription
// repository satisfies this structurally.
type SubscriptionPlanSource interface {
	GetActiveByUserID(ctx context.Context, userID string) (*models.Subscription, error)
	GetCoveringByUserID(ctx context.Context, userID string, at time.Time) (*models.Subscription, error)
	ListActiveByUserID(ctx context.Context, userID string) ([]*models.Subscription, error)
}

// PolicyService resolves principals, caches the limit catalog, and turns
// actions into decisions. Decide is the advisory pre-flight; Reserve
// (UsageService) is authoritative (spec §5.5).
type catalogSnapshot struct {
	limits      map[enums.PlanKey]map[enums.CounterKind]Limit
	creditCosts map[Action]int
	loadedAt    time.Time
}

type CostEntry struct {
	Action  Action
	Credits int
}

type PolicyService struct {
	subscriptions SubscriptionPlanSource
	counters      repositories.UsageCounterRepository
	limits        repositories.PlanFeatureLimitRepository
	creditCosts   repositories.ActionCreditCostRepository
	cfg           config.AccessConfig

	mu       sync.RWMutex
	snapshot *catalogSnapshot
}

// PolicyService is the UsageService LimitSource: limits re-resolve at Reserve
// time so a plan change between Decide and Reserve applies immediately.
var _ LimitSource = (*PolicyService)(nil)

// NewPolicyService builds the policy service. Never pass nil; wiring builds
// the snapshot before serving traffic.
func NewPolicyService(subscriptions SubscriptionPlanSource, counters repositories.UsageCounterRepository, limits repositories.PlanFeatureLimitRepository, creditCosts repositories.ActionCreditCostRepository, cfg config.AccessConfig) *PolicyService {
	if cfg.Timezone == "" {
		cfg.Timezone = "Asia/Ho_Chi_Minh"
	}
	if _, err := time.LoadLocation(cfg.Timezone); err != nil {
		slog.Error("invalid APP_TIMEZONE, period keys fall back to UTC", "value", cfg.Timezone)
	}
	return &PolicyService{subscriptions: subscriptions, counters: counters, limits: limits, creditCosts: creditCosts, cfg: cfg}
}

func (s *PolicyService) SnapshotCatalog(ctx context.Context) error {
	limitRows, lerr := s.limits.ListAll(ctx)
	costRows, cerr := s.creditCosts.List(ctx)
	if lerr != nil || cerr != nil {
		appErr := common.Internal()
		logger.Report(ctx, "policy catalog load failed", appErr,
			"limitsErr", errString(lerr), "costsErr", errString(cerr))
		s.mu.Lock()
		if s.snapshot == nil {
			s.snapshot = fallbackCatalogSnapshot()
		}
		s.mu.Unlock()
		return nil
	}

	limits := map[enums.PlanKey]map[enums.CounterKind]Limit{}
	for _, r := range limitRows {
		plan, ok := limits[r.PlanKey]
		if !ok {
			plan = map[enums.CounterKind]Limit{}
			limits[r.PlanKey] = plan
		}
		plan[r.CounterKey] = Limit{Enabled: r.IsEnabled, Value: r.LimitValue, Period: r.Period}
	}
	costs := defaultActionCreditCosts()
	present := map[Action]bool{}
	for _, r := range costRows {
		if _, ok := defaultCreditCosts[r.Action]; ok {
			costs[r.Action] = r.Credits
			present[r.Action] = true
		}
	}
	for _, action := range paidActions {
		if !present[action] {
			slog.WarnContext(ctx, "action credit cost missing; using fallback",
				"action", string(action), "credits", defaultCreditCosts[action])
		}
	}

	s.mu.Lock()
	s.snapshot = &catalogSnapshot{limits: limits, creditCosts: costs, loadedAt: time.Now()}
	s.mu.Unlock()
	slog.InfoContext(ctx, "policy catalog loaded", "limits", len(limitRows), "costs", len(costRows))
	return nil
}

func fallbackCatalogSnapshot() *catalogSnapshot {
	return &catalogSnapshot{
		limits:      defaultLimits(),
		creditCosts: defaultActionCreditCosts(),
		loadedAt:    time.Now(),
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// refreshSnapshot reloads when the TTL (30s) has passed; the admin PUT
// invalidates the writer's snapshot immediately (spec §5.6).
func (s *PolicyService) refreshSnapshot(ctx context.Context) {
	s.mu.RLock()
	stale := s.snapshot == nil || time.Since(s.snapshot.loadedAt) > 30*time.Second
	s.mu.RUnlock()
	if stale {
		_ = s.SnapshotCatalog(ctx)
	}
}

func (s *PolicyService) currentSnapshot() *catalogSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

// LimitsForPlan implements UsageService's LimitSource: resolved from the
// cached snapshot, refreshed on TTL. The returned map is a per-call copy;
// the cached snapshot stays immutable to callers.
func (s *PolicyService) LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]Limit, error) {
	s.refreshSnapshot(ctx)
	snap := s.currentSnapshot()
	if snap == nil {
		return defaultLimits()[plan], nil
	}
	planLimits, ok := snap.limits[plan]
	if !ok {
		return map[enums.CounterKind]Limit{}, nil
	}
	out := make(map[enums.CounterKind]Limit, len(planLimits))
	for k, v := range planLimits {
		out[k] = v
	}
	return out, nil
}

func (s *PolicyService) creditCost(action Action) int {
	snap := s.currentSnapshot()
	if snap != nil {
		if credits, ok := snap.creditCosts[action]; ok {
			return credits
		}
	}
	return defaultCreditCosts[action]
}

func (s *PolicyService) Charges(action Action) []Charge {
	return buildCharges(action, s.creditCost(action))
}

func (s *PolicyService) CreditCost(action Action) int {
	total := 0
	for _, ch := range s.Charges(action) {
		if ch.Counter == enums.CounterKindAICredit {
			total += ch.Amount
		}
	}
	return total
}

func (s *PolicyService) ActionCosts() []CostEntry {
	out := make([]CostEntry, 0, len(paidActions))
	for _, action := range paidActions {
		out = append(out, CostEntry{Action: action, Credits: s.creditCost(action)})
	}
	return out
}

// PlanCreditLimit returns a paid plan's ai_credit limit and the period that
// limit applies over. The pricing table renders both: a paid plan is not
// guaranteed to be monthly just because its plan code is 1m/3m/12m.
func (s *PolicyService) PlanCreditLimit(ctx context.Context, plan enums.SubscriptionPlan) (credits int, period enums.UsagePeriod, err error) {
	limits, err := s.LimitsForPlan(ctx, enums.PlanKey(plan))
	if err != nil {
		return 0, "", err
	}
	limit := limits[enums.CounterKindAICredit]
	if limit.Period == "" {
		limit.Period = enums.UsagePeriodMonth
	}
	return limit.Value, limit.Period, nil
}

// PlanMonthlyLimits is retained for the admin plan table, which only shows the
// count. It delegates so the period default lives in one place.
func (s *PolicyService) PlanMonthlyLimits(ctx context.Context, plan enums.SubscriptionPlan) (credits int, err error) {
	credits, _, err = s.PlanCreditLimit(ctx, plan)
	return credits, err
}

// CurrentPeriodKey implements GrantService's PeriodResolver: the target
// user's current plan period key — the period a grant lands in and expires
// with. Paid principals resolve their subscription cycle key; free principals
// use the calendar month.
func (s *PolicyService) CurrentPeriodKey(ctx context.Context, userID string) (string, error) {
	p, err := s.Principal(ctx, userID, false)
	if err != nil {
		return "", err
	}
	limits, err := s.LimitsForPlan(ctx, p.Plan)
	if err != nil {
		return "", err
	}
	limit := limits[enums.CounterKindAICredit]
	if limit.Period == "" {
		limit.Period = enums.UsagePeriodMonth
	}
	return s.PeriodKeyFor(p, limit.Period, time.Now().UTC()), nil
}

// Principal resolves the caller's plan: active paid subscription -> its plan;
// otherwise free. Admin short-circuits before the subscription read. A
// subscription lookup failure fails metering closed (503); only record-not-found
// resolves to free, and free content never consults the principal.
func (s *PolicyService) Principal(ctx context.Context, userID string, isAdmin bool) (Principal, error) {
	p, _, err := s.PrincipalWithSubscription(ctx, userID, isAdmin)
	return p, err
}

// PrincipalWithSubscription is Principal plus the subscription row itself,
// for callers (the usage/entitlements views) that also need StartedAt or
// ExpiresAt off the billing row — one read instead of resolving the plan via
// Principal and then re-querying the same row for its dates.
func (s *PolicyService) PrincipalWithSubscription(ctx context.Context, userID string, isAdmin bool) (Principal, *models.Subscription, error) {
	p := Principal{UserID: userID, Plan: enums.PlanKeyFree}
	if isAdmin {
		p.Plan = enums.PlanKeyAdmin
		p.IsAdmin = true
		return p, nil, nil
	}
	sub, err := s.subscriptions.GetActiveByUserID(ctx, userID)
	if err == nil && sub != nil {
		// GetActiveByUserID returns the newest-expiring row, which may be a
		// future-started stacked renewal/upgrade (started_at = the previous
		// row's expiry). The covering row owns both the active plan/limit
		// and the quota cycle until its window ends; the stacked row takes
		// over when its started_at arrives. That keeps a 1m -> 3m -> 12m
		// grant chain sequential and never resets counters mid-cycle
		// (spec §7.5).
		effective := sub
		now := time.Now().UTC()
		if sub.StartedAt != nil && sub.StartedAt.After(now) {
			cover, cerr := s.subscriptions.GetCoveringByUserID(ctx, userID, now)
			if cerr == nil && cover != nil {
				effective = cover
			} else if cerr != nil && !errors.Is(cerr, gorm.ErrRecordNotFound) {
				appErr := common.ServiceUnavailable("billing unavailable").WithCode(common.CodePolicyUnavailable)
				logger.Report(ctx, "covering subscription lookup failed", appErr, "userID", userID, "cause", cerr.Error())
				return Principal{}, nil, appErr
			}
		}
		p.Plan = enums.PlanKey(effective.Plan)
		p.SubID = effective.ID
		if effective.StartedAt != nil {
			p.CycleAnchor = *effective.StartedAt
		}
		return p, effective, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		// Billing-store failure must fail metering closed (503), never
		// silently re-plan a paid user as free — a 429 paywall for a paying
		// user, or a charge capped at the free limit, is worse than a retry
		// (fault F3). Free content never consults the principal, so no read
		// path regresses.
		appErr := common.ServiceUnavailable("billing unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "subscription lookup failed", appErr, "userID", userID, "cause", err.Error())
		return Principal{}, nil, appErr
	}
	return p, nil, nil
}

// ActiveSubscriptions returns the user's active subscription timeline
// (covering row plus any future stacked rows) oldest-first. Store errors fail
// closed with 503 policy_unavailable, matching the billing-read contract.
func (s *PolicyService) ActiveSubscriptions(ctx context.Context, userID string) ([]*models.Subscription, error) {
	rows, err := s.subscriptions.ListActiveByUserID(ctx, userID)
	if err != nil {
		appErr := common.ServiceUnavailable("billing unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "active subscriptions lookup failed", appErr, "userID", userID, "cause", err.Error())
		return nil, appErr
	}
	return rows, nil
}

// PeriodKey cuts the usage period key in the configured location.
func (s *PolicyService) PeriodKey(period enums.UsagePeriod, now time.Time) string {
	return periodKeyFor(period, now, s.cfg.Location())
}

// PeriodKeyFor cuts the period key for one principal (F2): paid plans
// anchor to their subscription cycle; free/admin anchor to the calendar.
func (s *PolicyService) PeriodKeyFor(p Principal, period enums.UsagePeriod, now time.Time) string {
	return cycleKeyFor(p, period, now, s.cfg.Location())
}

// ResetAtFor is the first instant of the principal's next period.
func (s *PolicyService) ResetAtFor(p Principal, period enums.UsagePeriod, now time.Time) time.Time {
	if period == enums.UsagePeriodMonth && p.SubID != "" && !p.CycleAnchor.IsZero() {
		_, _, reset := CycleBounds(p.CycleAnchor, now, s.cfg.Location())
		return reset
	}
	return s.ResetAt(period, now)
}

// Location returns the configured quota-period location. Callers that
// reserve (Task 11, Task 12) must cut period keys with this exact location
// so a hold's keys match the snapshot Decide read.
func (s *PolicyService) Location() *time.Location {
	return s.cfg.Location()
}

// ResetAt is the first instant of the next period, in the configured
// location (spec §7.4).
func (s *PolicyService) ResetAt(period enums.UsagePeriod, now time.Time) time.Time {
	loc := s.cfg.Location()
	local := now.In(loc)
	switch period {
	case enums.UsagePeriodDay:
		return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	case enums.UsagePeriodTotal:
		return time.Time{} // never resets
	default:
		return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 1, 0)
	}
}

// Decide is the advisory pre-flight (spec §5.5): resolve principal, load
// usage, evaluate purely. Denials carry the coded AppError for the wire;
// free actions never touch the stores.
func (s *PolicyService) Decide(ctx context.Context, userID string, isAdmin bool, action Action) (Decision, error) {
	p, err := s.Principal(ctx, userID, isAdmin)
	if err != nil {
		return Decision{}, err
	}
	charges := s.Charges(action)
	if len(charges) == 0 {
		return Evaluate(p, action, nil, nil, nil), nil
	}
	limits, err := s.LimitsForPlan(ctx, p.Plan)
	if err != nil {
		return Decision{}, err
	}
	now := time.Now().UTC()
	usage := UsageSnapshot{}
	if !isAdmin {
		rows, err := s.counters.ListByUser(ctx, userID)
		if err != nil {
			appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
			logger.Report(ctx, "decide usage read failed", appErr, "userID", userID, "cause", err.Error())
			return Decision{}, appErr
		}
		for _, r := range rows {
			lim, ok := limits[r.CounterKey]
			if !ok {
				// Counters absent from the plan snapshot carry no period to
				// cut a key with; Evaluate denies them as feature_not_in_plan
				// anyway, so they must not seed the usage snapshot.
				continue
			}
			if r.PeriodKey == s.PeriodKeyFor(p, lim.Period, now) {
				usage[r.CounterKey] = CounterUsage{Used: r.Used, Reserved: r.Reserved, Granted: r.Granted}
			}
		}
	}
	d := Evaluate(p, action, charges, limits, usage)
	if d.LimitingCounter != "" {
		if lim, ok := limits[d.LimitingCounter]; ok && lim.Period != enums.UsagePeriodTotal {
			resetAt := s.ResetAtFor(p, lim.Period, now)
			d.ResetAt = &resetAt
		}
	}
	slog.InfoContext(ctx, "access decision", "action", string(action), "plan", string(p.Plan),
		"allow", d.Allow, "code", d.Code, "remaining", d.Remaining)
	return d, nil
}

// AppError maps a denial Decision onto the wire error (spec §9 example
// body). Allow decisions return nil.
func AppError(d Decision) *common.AppError {
	if d.Allow {
		return nil
	}
	base := common.Forbidden("this feature is not available on your plan")
	switch d.Code {
	case common.CodeInsufficientCredits:
		base = common.TooManyRequests("insufficient AI credits")
	case common.CodeFeatureNotInPlan:
		base = common.Forbidden("this feature is not in your plan")
	}
	return base.WithCode(d.Code).WithDetails(map[string]any{
		"code":         d.Code,
		"feature":      string(d.LimitingCounter),
		"required":     requiredFor(d),
		"limit":        d.Limit,
		"used":         d.Used,
		"remaining":    d.Remaining,
		"resetAt":      resetAtDetail(d.ResetAt),
		"requiredPlan": string(d.RequiredPlan),
		"upgradeUrl":   "/payments/pricing",
	})
}

// requiredFor names the limiting charge's amount: how many units the denied
// action needed, so the UI can say "needs 2 credits".
func requiredFor(d Decision) int {
	for _, ch := range d.Charges {
		if ch.Counter == d.LimitingCounter {
			return ch.Amount
		}
	}
	return 0
}

// resetAtDetail renders the reset instant RFC3339, or nil when the limiting
// counter never resets (total periods) — the UI shows "no reset" instead of
// a bogus date.
func resetAtDetail(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(time.RFC3339)
}
