package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
)

// ReservationStatus reports what a Reserve call found or did.
type ReservationStatus string

const (
	ReservationStatusReserved   ReservationStatus = "reserved"
	ReservationStatusCommitted  ReservationStatus = "committed"
	ReservationStatusInProgress ReservationStatus = "in_progress"
)

// Reservation is the group handle a service holds between Reserve and
// Commit/Release. ID is the group id shared by every event row of the hold.
type Reservation struct {
	ID     string
	Status ReservationStatus
}

// LimitSource re-resolves limits at Reserve time so a plan change between
// the advisory Decide and the authoritative Reserve applies immediately
// (spec §7.1). PolicyService implements it structurally.
type LimitSource interface {
	LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]Limit, error)
}

// UsageService owns the metering writes: Reserve/Commit/Release plus the
// expiry sweeper (spec §7). Constructed once and held by the access module.
type UsageService struct {
	counters repositories.UsageCounterRepository
	events   repositories.UsageEventRepository
	tx       repositories.TransactionManager
	limits   LimitSource
}

// NewUsageService builds the metering service. Never pass nil; a nil
// LimitSource must be caught by the caller (wiring) instead.
func NewUsageService(counters repositories.UsageCounterRepository, events repositories.UsageEventRepository, tx repositories.TransactionManager, limits LimitSource) *UsageService {
	return &UsageService{counters: counters, events: events, tx: tx, limits: limits}
}

// periodKeyFor cuts the usage period key in the configured location. The
// location is provided by the caller (PolicyService owns APP_TIMEZONE).
func periodKeyFor(period enums.UsagePeriod, now time.Time, loc *time.Location) string {
	local := now.In(loc)
	switch period {
	case enums.UsagePeriodDay:
		return local.Format("2006-01-02")
	case enums.UsagePeriodTotal:
		return "all"
	default:
		return local.Format("2006-01")
	}
}

// Reserve atomically holds every counter an action charges (spec §7.1).
// The unique (user_id, idempotency_key) rows are the exactly-once guard;
// committed rows replay as committed, unexpired holds report in_progress,
// and released/expired rows are reused — never re-inserted.
func (s *UsageService) Reserve(ctx context.Context, p Principal, action enums.AccessAction, charges []Charge, idempotencyBase string, refType enums.UsageRefType, refID string, lease time.Duration, now time.Time, loc *time.Location) (*Reservation, error) {
	userID, plan := p.UserID, p.Plan
	limits, err := s.limits.LimitsForPlan(ctx, plan)
	if err != nil {
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "reserve limits unavailable", appErr, "userID", userID, "plan", string(plan))
		return nil, appErr
	}
	reservationID := NewReservationID()
	res := &Reservation{ID: reservationID, Status: ReservationStatusReserved}

	err = s.tx.Run(ctx, func(tx *gorm.DB) error {
		events := s.events.WithTx(tx)
		counters := s.counters.WithTx(tx)

		keys := make([]string, 0, len(charges))
		byKey := map[string]Charge{}
		for _, ch := range charges {
			key := idempotencyBase + ":" + string(ch.Counter)
			keys = append(keys, key)
			byKey[key] = ch
		}
		existing, err := events.ListByIdempotencyKeysForUpdate(ctx, userID, keys)
		if err != nil {
			return err
		}
		found := map[string]*models.UsageEvent{}
		for _, e := range existing {
			found[e.IdempotencyKey] = e
		}

		// Replay semantics (spec §7.2), decided on locked rows. A partial
		// group (some keys present, some absent) is an inconsistent state a
		// crash cannot produce through this path — fail closed, never mint
		// a hold around it.
		if len(found) > 0 && len(found) < len(keys) {
			return errInconsistentReservation
		}
		if len(found) == len(keys) && len(charges) > 0 {
			committed, reservedLive := 0, 0
			for _, e := range found {
				switch e.Status {
				case enums.UsageEventStatusCommitted:
					committed++
				case enums.UsageEventStatusReserved:
					if e.ExpiresAt == nil || e.ExpiresAt.After(now) {
						reservedLive++
					}
				}
			}
			if committed == len(keys) {
				res.ID = firstReservationID(found)
				res.Status = ReservationStatusCommitted
				return nil
			}
			if committed > 0 {
				// Some rows settled while siblings did not: the group is
				// torn, and settling around it would double-charge.
				return errInconsistentReservation
			}
			if reservedLive > 0 {
				appErr := common.Conflict("a request for this item is already in progress").WithCode("in_progress")
				return &inProgressError{appErr}
			}
		}

		expiresAt := now.Add(lease)
		// Period keys are cut once per idempotency key and shared by the
		// rewrite and the counter hold below: a reused row is rewritten
		// under the CURRENT key (a month rollover or a new SubID since the
		// release must not settle against the row's stale key — ErrCounterDrift).
		periodKeys := make(map[string]string, len(keys))
		for _, key := range keys {
			ch := byKey[key]
			lim := limits[ch.Counter]
			periodKeys[key] = cycleKeyFor(p, lim.Period, now, loc)
		}
		for _, key := range keys {
			ch := byKey[key]
			if e, ok := found[key]; ok {
				// Released or expired: reuse the row under the new group,
				// rewriting the charge to the current action/amount/period so the
				// later CommitTx settles exactly what the counters reserved.
				// A row that did not move was settled concurrently — fail
				// closed rather than inserting a duplicate idempotency key.
				reused, err := events.ReuseAsReserved(ctx, e.ID, reservationID, action, ch.Amount, periodKeys[key], expiresAt)
				if err != nil {
					return err
				}
				if !reused {
					return errInconsistentReservation
				}
				continue
			}
			if err := events.Insert(ctx, &models.UsageEvent{
				ReservationID:  reservationID,
				UserID:         userID,
				CounterKey:     ch.Counter,
				PeriodKey:      periodKeys[key],
				Action:         action,
				Amount:         ch.Amount,
				Status:         enums.UsageEventStatusReserved,
				IdempotencyKey: key,
				RefType:        refType,
				RefID:          refID,
				ExpiresAt:      &expiresAt,
			}); err != nil {
				// A duplicate key means a concurrent Reserve won the same
				// idempotency key first: report in_progress (409), not a
				// store outage — the other holder owns the action.
				if isDuplicateKeyError(err) {
					appErr := common.Conflict("a request for this item is already in progress").WithCode("in_progress")
					return &inProgressError{appErr}
				}
				return err
			}
		}
		for _, key := range keys {
			ch := byKey[key]
			lim := limits[ch.Counter]
			ok, err := counters.Reserve(ctx, userID, ch.Counter, periodKeys[key], ch.Amount, lim.Value)
			if err != nil {
				return err
			}
			if !ok {
				used, remaining, granted := currentUsage(ctx, counters, p, ch.Counter, lim, now, loc)
				effective := lim
				effective.Value += granted
				appErr := common.TooManyRequests(limitMessageFor(ch.Counter)).
					WithCode(limitCodeFor(ch.Counter)).
					WithDetails(quotaDetails(ch, effective, used, remaining, resetAtForPrincipal(p, lim.Period, now, loc)))
				return &denyError{appErr}
			}
		}
		return nil
	})
	if err != nil {
		var inProgress *inProgressError
		if errors.As(err, &inProgress) {
			return &Reservation{ID: reservationID, Status: ReservationStatusInProgress}, inProgress.AppError
		}
		var deny *denyError
		if errors.As(err, &deny) {
			logger.Report(ctx, "reserve denied", deny.AppError, "userID", userID, "base", idempotencyBase)
			return nil, deny.AppError
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "reserve failed", appErr, "userID", userID, "base", idempotencyBase, "cause", err.Error())
		return nil, appErr
	}
	slog.InfoContext(ctx, "usage reserved", "userID", userID, "reservationID", reservationID, "base", idempotencyBase)
	return res, nil
}

// mapSettleError maps a counter-drift sentinel to a 500 with a distinct log
// key (fault F6: the event ledger moved but no counter row did — a human
// must reconcile). Every other store error passes through untouched so the
// caller keeps its existing 503 mapping.
func mapSettleError(ctx context.Context, err error, op string) error {
	if errors.Is(err, repositories.ErrCounterDrift) {
		appErr := common.Internal()
		logger.Report(ctx, "counter drift during "+op, appErr, "cause", err.Error())
		return appErr
	}
	return err
}

// Commit settles the whole group in one transaction: used += amount,
// reserved -= amount per event row. Idempotent — a second commit settles
// zero rows and touches nothing (spec §7.1).
func (s *UsageService) Commit(ctx context.Context, reservationID string) error {
	err := s.tx.Run(ctx, func(tx *gorm.DB) error {
		return s.CommitTx(ctx, tx, reservationID)
	})
	if err != nil {
		if errors.Is(err, repositories.ErrCounterDrift) {
			return mapSettleError(ctx, err, "commit")
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "commit failed", appErr, "reservationID", reservationID, "cause", err.Error())
		return appErr
	}
	slog.InfoContext(ctx, "usage committed", "reservationID", reservationID)
	return nil
}

// CommitTx is Commit's transactional body over the caller's handle: settles
// the group's rows and commits the counters without opening a nested
// transaction. Consuming modules run it inside their own tx.Run together
// with the state write, so the output row and its charge commit atomically.
func (s *UsageService) CommitTx(ctx context.Context, tx *gorm.DB, reservationID string) error {
	events := s.events.WithTx(tx)
	counters := s.counters.WithTx(tx)
	rows, err := events.SettleReserved(ctx, reservationID, enums.UsageEventStatusCommitted)
	if err != nil {
		return err
	}
	for _, e := range rows {
		if err := counters.Commit(ctx, e.UserID, e.CounterKey, e.PeriodKey, e.Amount); err != nil {
			return err
		}
	}
	return nil
}

// Release returns the whole group's holds. Idempotent in the same way.
func (s *UsageService) Release(ctx context.Context, reservationID string) error {
	err := s.tx.Run(ctx, func(tx *gorm.DB) error {
		events := s.events.WithTx(tx)
		counters := s.counters.WithTx(tx)
		rows, err := events.SettleReserved(ctx, reservationID, enums.UsageEventStatusReleased)
		if err != nil {
			return err
		}
		for _, e := range rows {
			if err := counters.Release(ctx, e.UserID, e.CounterKey, e.PeriodKey, e.Amount); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, repositories.ErrCounterDrift) {
			return mapSettleError(ctx, err, "release")
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "release failed", appErr, "reservationID", reservationID, "cause", err.Error())
		return appErr
	}
	slog.InfoContext(ctx, "usage released", "reservationID", reservationID)
	return nil
}

// voiceChargeKeys is the single-currency economy's charge key. Voice actions
// charge only ai_credit (policy.go), so the by-base settle is complete.
func voiceChargeKeys(idempotencyBase string) []string {
	return []string{idempotencyBase + ":" + string(enums.CounterKindAICredit)}
}

// settleByBaseTx moves one base's still-reserved rows to status and adjusts
// the counters in the caller's transaction. It returns the settled amount so
// callers that need it can report it.
func (s *UsageService) settleByBaseTx(ctx context.Context, tx *gorm.DB, userID, idempotencyBase string, status enums.UsageEventStatus) (int, error) {
	events := s.events.WithTx(tx)
	rows, err := events.SettleReservedByKeys(ctx, userID, voiceChargeKeys(idempotencyBase), status)
	if err != nil {
		return 0, err
	}
	counters := s.counters.WithTx(tx)
	total := 0
	for _, e := range rows {
		switch status {
		case enums.UsageEventStatusCommitted:
			err = counters.Commit(ctx, e.UserID, e.CounterKey, e.PeriodKey, e.Amount)
		case enums.UsageEventStatusReleased:
			err = counters.Release(ctx, e.UserID, e.CounterKey, e.PeriodKey, e.Amount)
		default:
			return 0, fmt.Errorf("unsupported settle status %q", status)
		}
		if err != nil {
			return 0, err
		}
		total += e.Amount
	}
	return total, nil
}

// CommitByBaseTx is CommitByBase's transactional body: the caller runs it in
// the same transaction as the state write (pending -> live), so a live
// conversation and its charge commit atomically.
func (s *UsageService) CommitByBaseTx(ctx context.Context, tx *gorm.DB, userID, idempotencyBase string) (int, error) {
	return s.settleByBaseTx(ctx, tx, userID, idempotencyBase, enums.UsageEventStatusCommitted)
}

// ReleaseByBaseTx releases one base's hold in the caller's transaction.
func (s *UsageService) ReleaseByBaseTx(ctx context.Context, tx *gorm.DB, userID, idempotencyBase string) error {
	_, err := s.settleByBaseTx(ctx, tx, userID, idempotencyBase, enums.UsageEventStatusReleased)
	return err
}

// ReleaseByBase releases one base's hold in its own transaction. It is used
// for best-effort cleanup (End, Finalize, a pending 404) where no state
// write needs to share the transaction. A no-op when nothing is reserved.
func (s *UsageService) ReleaseByBase(ctx context.Context, userID, idempotencyBase string) error {
	err := s.tx.Run(ctx, func(tx *gorm.DB) error {
		return s.ReleaseByBaseTx(ctx, tx, userID, idempotencyBase)
	})
	if err != nil {
		if errors.Is(err, repositories.ErrCounterDrift) {
			return mapSettleError(ctx, err, "release by base")
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "release by base failed", appErr, "userID", userID, "base", idempotencyBase, "cause", err.Error())
		return appErr
	}
	slog.InfoContext(ctx, "usage released by base", "userID", userID, "base", idempotencyBase)
	return nil
}

// SweepExpired releases every expired hold (spec §7.3): crash recovery for
// reservations abandoned between Reserve and Commit/Release. The expiry
// transition and every counter release run in ONE transaction — the count
// is returned only when the whole batch settles, except that a per-row
// counter drift (fault F6: the event ledger moved but no counter row did)
// is logged and skipped so one drifted row cannot wedge the sweeper: the
// event transition for that row still commits (it is already past lease)
// and the sweep advances. Any other store error still rolls back the whole
// batch (existing atomicity + 503 mapping for store outages).
func (s *UsageService) SweepExpired(ctx context.Context) (int, error) {
	var rows []*models.UsageEvent
	err := s.tx.Run(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = s.events.WithTx(tx).ReleaseExpired(ctx, time.Now().UTC(), common.SweeperBatch)
		if err != nil {
			return err
		}
		counters := s.counters.WithTx(tx)
		for _, e := range rows {
			if err := counters.Release(ctx, e.UserID, e.CounterKey, e.PeriodKey, e.Amount); err != nil {
				if errors.Is(err, repositories.ErrCounterDrift) {
					// One drifted row must not wedge the batch (the next
					// sweep selects the same oldest rows): log it with the
					// distinct drift key and advance to the next row. The
					// event transition for this row still commits — it is
					// already past lease — while a human reconciles the
					// counter.
					logger.Report(ctx, "counter drift during sweep release", common.Internal(),
						"userID", e.UserID, "counter", string(e.CounterKey), "periodKey", e.PeriodKey,
						"cause", err.Error())
					continue
				}
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, repositories.ErrCounterDrift) {
			return 0, mapSettleError(ctx, err, "sweep")
		}
		appErr := common.ServiceUnavailable("policy unavailable").WithCode(common.CodePolicyUnavailable)
		logger.Report(ctx, "sweep failed", appErr, "cause", err.Error())
		return 0, appErr
	}
	if len(rows) > 0 {
		slog.InfoContext(ctx, "swept expired reservations", "count", len(rows))
	}
	return len(rows), nil
}

// StartSweeper runs SweepExpired on the house cadence until the context is
// cancelled. Started once from the access module wiring (process lifetime).
func (s *UsageService) StartSweeper(ctx context.Context) {
	ticker := time.NewTicker(common.SweeperInterval)
	go func() {
		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return
			case <-ticker.C:
				if _, err := s.SweepExpired(ctx); err != nil {
					// Already logged by SweepExpired; the loop must survive.
					continue
				}
			}
		}
	}()
}

// inProgressError and denyError carry pre-built AppErrors through the tx
// boundary without them being mistaken for store failures.
// errInconsistentReservation fails the tx closed when the locked rows form a
// group no crash path can produce: partial keys, mixed committed/sibling
// states, or a reuse that moved nothing. The outer mapping turns it into a
// 503 policy_unavailable — paid AI fails closed (spec §12).
var errInconsistentReservation = errors.New("inconsistent reservation state")

type inProgressError struct{ *common.AppError }
type denyError struct{ *common.AppError }

func (e *inProgressError) Error() string { return e.AppError.Error() }
func (e *denyError) Error() string       { return e.AppError.Error() }

// isDuplicateKeyError reports a unique-violation (23505): a concurrent
// Reserve won the same idempotency key first, so the loser reports
// in_progress rather than a store outage.
func isDuplicateKeyError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func limitCodeFor(_ enums.CounterKind) string { return common.CodeInsufficientCredits }

func limitMessageFor(_ enums.CounterKind) string { return "insufficient AI credits" }

func quotaDetails(ch Charge, lim Limit, used, remaining int, resetAt *time.Time) map[string]any {
	var resetAtValue any
	if resetAt != nil {
		resetAtValue = resetAt.Format(time.RFC3339)
	}
	return map[string]any{
		"code":       limitCodeFor(ch.Counter),
		"feature":    string(ch.Counter),
		"required":   ch.Amount,
		"limit":      lim.Value,
		"used":       used,
		"remaining":  remaining,
		"resetAt":    resetAtValue,
		"upgradeUrl": "/payments/pricing",
	}
}

// resetAtFor is the first instant of the next period in loc — the same math
// PolicyService.ResetAt applies, so advisory (Decide) and authoritative
// (Reserve) denials report the same reset instant. Total periods never
// reset: nil.
func resetAtFor(period enums.UsagePeriod, now time.Time, loc *time.Location) *time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	var next time.Time
	switch period {
	case enums.UsagePeriodDay:
		next = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	case enums.UsagePeriodTotal:
		return nil
	default:
		next = time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 1, 0)
	}
	return &next
}

// resetAtForPrincipal is the first instant of the principal's next period —
// the cycle boundary for cycled month principals, the calendar math
// otherwise. Advisory (Decide) and authoritative (Reserve) denials report
// the same instant. Total periods never reset: nil.
func resetAtForPrincipal(p Principal, period enums.UsagePeriod, now time.Time, loc *time.Location) *time.Time {
	if period == enums.UsagePeriodMonth && p.SubID != "" && !p.CycleAnchor.IsZero() {
		_, _, reset := CycleBounds(p.CycleAnchor, now, loc)
		return &reset
	}
	return resetAtFor(period, now, loc)
}

// currentUsage reads the live used+reserved total and current-period grant
// for one counter inside the Reserve transaction so the denial can report
// used/remaining. A read failure degrades to zeros — the denial itself (429)
// still stands.
func currentUsage(ctx context.Context, counters repositories.UsageCounterRepository, p Principal, counter enums.CounterKind, lim Limit, now time.Time, loc *time.Location) (used, remaining, granted int) {
	rows, err := counters.ListByUser(ctx, p.UserID)
	if err != nil {
		return 0, 0, 0
	}
	key := cycleKeyFor(p, lim.Period, now, loc)
	for _, r := range rows {
		if r.CounterKey == counter && r.PeriodKey == key {
			used = r.Used + r.Reserved
			granted = r.Granted
		}
	}
	remaining = lim.Value + granted - used
	if remaining < 0 {
		remaining = 0
	}
	return used, remaining, granted
}

func firstReservationID(found map[string]*models.UsageEvent) string {
	for _, e := range found {
		return e.ReservationID
	}
	return ""
}
