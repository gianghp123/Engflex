//go:build integration

// Real-Postgres verification (spec §14, and the repo rule that the emitted
// SQL must run against a real database): the atomic limit guard under
// concurrency, never-negative counters, sweeper expiry, and period keys.
// Run with: DATABASE_URL=... go test -tags=integration ./internal/modules/access/... -count=1 -v
package tests

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/repositories"
	accessservices "engflex-api/internal/modules/access/services"
)

func newIntegrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; usage integration suite requires a migrated Postgres")
	}
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	require.NoError(t, err)
	return db
}

func uniqueUser(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("it_user_%d", time.Now().UnixNano())
}

type staticLimits struct{}

func (staticLimits) LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]accessservices.Limit, error) {
	return map[enums.CounterKind]accessservices.Limit{
		enums.CounterKindAICredit: {Enabled: true, Value: 1, Period: enums.UsagePeriodMonth},
	}, nil
}

func TestReserveAtomicUnderConcurrency(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		staticLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()

	// Keep the stress meaningful without exhausting the shared dev Postgres
	// connection limit: 100 concurrent transactions can produce fail-closed
	// 503s ("too many clients") unrelated to the atomicity under test.
	const goroutines = 20
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed, denied429, denied409 := 0, 0, 0
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
				[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
				fmt.Sprintf("scenario_start:%d", i), enums.UsageRefTypeConversation, fmt.Sprintf("%d", i),
				2*time.Minute, time.Now().UTC(), time.UTC)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				allowed++
				return
			}
			appErr := &common.AppError{}
			if assert.ErrorAs(t, err, &appErr) {
				switch appErr.Status {
				case 429:
					denied429++
				case 409:
					denied409++
				default:
					t.Errorf("unexpected status %d: %s", appErr.Status, appErr.Message)
				}
			}
		}(i)
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, allowed, "exactly one reservation may pass a limit of 1")
	assert.Equal(t, goroutines-1, denied429+denied409)

	type row struct {
		Used     int
		Reserved int
	}
	var r row
	require.NoError(t, db.Raw("SELECT used, reserved FROM usage_counters WHERE user_id = ? AND counter_key = 'ai_credit'", user).Scan(&r).Error)
	assert.Equal(t, 1, r.Used+r.Reserved, "exactly one unit is held")
	assert.GreaterOrEqual(t, r.Reserved, 0)
	assert.GreaterOrEqual(t, r.Used, 0, "counters never go negative")
}

func TestReserveReuseAfterReleaseAndExpiry(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		staticLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()
	const base = "scenario_start:reuse-test"

	// Reserve then release: the counter hold must vanish.
	res, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
		base, enums.UsageRefTypeConversation, "reuse", 2*time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res.Status)
	require.NoError(t, svc.Release(ctx, res.ID))

	// Same key again: the row is reused, a fresh hold applies, and a new
	// reservation id is returned — no second event row is created.
	res2, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
		base, enums.UsageRefTypeConversation, "reuse", 2*time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res2.Status)
	assert.NotEqual(t, res.ID, res2.ID, "reuse mints a new group id")

	require.NoError(t, svc.Commit(ctx, res2.ID))
	// Committed replays are free.
	res3, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
		base, enums.UsageRefTypeConversation, "reuse", 2*time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	assert.Equal(t, accessservices.ReservationStatusCommitted, res3.Status)

	var events int64
	require.NoError(t, db.Raw("SELECT count(*) FROM usage_events WHERE user_id = ? AND idempotency_key LIKE ?", user, base+":%").Scan(&events).Error)
	assert.Equal(t, int64(1), events, "reuse never duplicates audit rows")
}

func TestSweeperReleasesExpiredReservations(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		staticLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()

	// Reserve with a lease already in the past: the sweeper must pick it up.
	res, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
		"scenario_start:sweep-test", enums.UsageRefTypeConversation, "sweep", -time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res.Status)

	released, err := svc.SweepExpired(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, released, 1)

	var reservedHolds int64
	require.NoError(t, db.Raw(
		"SELECT count(*) FROM usage_events WHERE user_id = ? AND status = 'reserved'", user).Scan(&reservedHolds).Error)
	assert.Equal(t, int64(0), reservedHolds)

	type row struct {
		Used     int
		Reserved int
	}
	var r row
	require.NoError(t, db.Raw(
		"SELECT used, reserved FROM usage_counters WHERE user_id = ? AND counter_key = 'ai_credit'", user).Scan(&r).Error)
	assert.Equal(t, 0, r.Reserved, "the expired hold is released")
	assert.Equal(t, 0, r.Used)
}

func TestReserveRejectsOverLimitOnFreshRow(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		staticLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()

	// Fresh user, amount 2 against a limit of 1: the guarded fresh-insert
	// path must deny without creating a counter row (Task 6 fix).
	_, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}},
		"scenario_start:fresh-over-limit", enums.UsageRefTypeConversation, "fresh-over-limit",
		2*time.Minute, time.Now().UTC(), time.UTC)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, 429, appErr.Status)
	assert.Equal(t, common.CodeInsufficientCredits, appErr.Code)

	var held int64
	require.NoError(t, db.Raw(
		"SELECT count(*) FROM usage_counters WHERE user_id = ? AND reserved > 0", user).Scan(&held).Error)
	assert.Equal(t, int64(0), held, "no counter row may hold reserved units for a denied fresh reserve")

	var events int64
	require.NoError(t, db.Raw(
		"SELECT count(*) FROM usage_events WHERE user_id = ?", user).Scan(&events).Error)
	assert.Equal(t, int64(0), events, "the denied reserve's event insert rolls back with the tx")
}

// Same-base concurrency (spec §7.2 exactly-once): 20 goroutines racing one
// idempotency base elect exactly one Reserved holder; every loser reports
// in_progress (409). The ledger holds exactly 1 event row and the
// ai_credit counter holds exactly 1 unit.
func TestReserveSameBaseConcurrent(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		staticLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()
	base := fmt.Sprintf("conversation:same-%d", time.Now().UnixNano())

	const goroutines = 20
	start := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	reserved, inProgress, other := 0, 0, 0
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// A voice start reserves one ai_credit hold under the shared
			// base; the unique key is the exactly-once guard.
			_, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
				[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
				base, enums.UsageRefTypeConversation, "conv-same",
				2*time.Minute, time.Now().UTC(), time.UTC)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				reserved++
				return
			}
			appErr := &common.AppError{}
			if assert.ErrorAs(t, err, &appErr) && appErr.Status == 409 && appErr.Code == "in_progress" {
				inProgress++
				return
			}
			other++
		}()
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, reserved, "exactly one holder wins the base")
	assert.Equal(t, goroutines-1, inProgress, "every loser replays in_progress")
	assert.Equal(t, 0, other, "no loser fails any other way")

	var events int64
	require.NoError(t, db.Raw("SELECT count(*) FROM usage_events WHERE user_id = ? AND idempotency_key LIKE ?", user, base+":%").Scan(&events).Error)
	assert.Equal(t, int64(1), events, "one audit row per action, never duplicated")

	type row struct {
		Counter  string
		Used     int
		Reserved int
	}
	var rows []row
	require.NoError(t, db.Raw("SELECT counter_key AS counter, used, reserved FROM usage_counters WHERE user_id = ?", user).Scan(&rows).Error)
	require.Len(t, rows, 1)
	for _, r := range rows {
		assert.Equal(t, 1, r.Used+r.Reserved, "counter %s holds exactly one unit", r.Counter)
	}
}

// Grant ledger + effective limit: a grant creates the counter row with
// granted > 0, Reserve accepts up to limit+granted through the real SQL
// guard, a duplicate ledgerRef conflicts without double incrementing, and
// the grant does not leak into the next period.
func TestGrantExtendsLimitAndIsIdempotent(t *testing.T) {
	db := newIntegrationDB(t)
	events := repositories.NewUsageEventRepository(db)
	counters := repositories.NewUsageCounterRepository(db)
	txManager := repositories.NewTransactionManager(db)
	usageSvc := accessservices.NewUsageService(counters, events, txManager, staticLimits{})
	grantSvc := accessservices.NewGrantService(
		repositories.NewCreditGrantRepository(db), counters, txManager, monthResolver{})
	user := uniqueUser(t)
	ctx := context.Background()
	ledgerRef := fmt.Sprintf("grant-%d", time.Now().UnixNano())

	granted, err := grantSvc.Grant(ctx, accessservices.GrantInput{
		Actor: "admin_1", UserID: user, LedgerRef: ledgerRef, Reason: "support", Amount: 1,
	})
	require.NoError(t, err)
	require.Equal(t, 1, granted)

	now := time.Now().UTC()
	base := fmt.Sprintf("scenario_start:grant-%d", time.Now().UnixNano())
	charges := []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 2}}
	res, err := usageSvc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, charges,
		base, enums.UsageRefTypeConversation, "grant-ok", 2*time.Minute, now, time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res.Status)
	require.NoError(t, usageSvc.Commit(ctx, res.ID))

	_, err = grantSvc.Grant(ctx, accessservices.GrantInput{
		Actor: "admin_1", UserID: user, LedgerRef: ledgerRef, Reason: "support", Amount: 1,
	})
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Status)
	require.Equal(t, "already_granted", appErr.Code)

	type row struct {
		Used    int
		Granted int
	}
	var r row
	require.NoError(t, db.Raw("SELECT used, granted FROM usage_counters WHERE user_id = ? AND counter_key = 'ai_credit'", user).Scan(&r).Error)
	assert.Equal(t, 2, r.Used, "limit 1 + granted 1 allowed a 2-credit reserve")
	assert.Equal(t, 1, r.Granted, "duplicate ledgerRef never increments granted twice")

	// Next period has no counter row, so the grant does not carry over.
	_, err = usageSvc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, charges,
		base+":next", enums.UsageRefTypeConversation, "grant-next", 2*time.Minute, now.AddDate(0, 1, 0), time.UTC)
	requireAppError(t, err, 429)
}

// monthResolver is the integration-suite PeriodResolver: the calendar
// month the meter cuts Reserve period keys with, so a grant lands in the
// same current period the tests charge.
type monthResolver struct{}

func (monthResolver) CurrentPeriodKey(context.Context, string) (string, error) {
	return time.Now().UTC().Format("2006-01"), nil
}

// generousLimits allows multi-credit holds so the reuse test can change the
// charge between release and retry (staticLimits caps at 1).
type generousLimits struct{}

func (generousLimits) LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]accessservices.Limit, error) {
	return map[enums.CounterKind]accessservices.Limit{
		enums.CounterKindAICredit: {Enabled: true, Value: 100, Period: enums.UsagePeriodMonth},
	}, nil
}

// A reused row adopts the current charge (Important 1): reserve amount 1,
// release, reserve the same key with amount 3 under a different action,
// commit. The ledger row must carry amount 3 and the new action, and the
// counter must settle 3 used with nothing stranded in reserved.
func TestReserveReuseAdoptsCurrentCharge(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		generousLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()
	const base = "scenario_start:reuse-charge"

	res, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionScenarioStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}},
		base, enums.UsageRefTypeConversation, "reuse-charge", 2*time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res.Status)
	require.NoError(t, svc.Release(ctx, res.ID))

	res2, err := svc.Reserve(ctx, accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 3}},
		base, enums.UsageRefTypeConversation, "reuse-charge", 2*time.Minute, time.Now().UTC(), time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res2.Status)
	require.NoError(t, svc.Commit(ctx, res2.ID))

	var amount int64
	require.NoError(t, db.Raw("SELECT amount FROM usage_events WHERE user_id = ? AND idempotency_key = ?",
		user, base+":ai_credit").Scan(&amount).Error)
	assert.Equal(t, int64(3), amount, "the reused row carries the current amount")
	var action string
	require.NoError(t, db.Raw("SELECT action FROM usage_events WHERE user_id = ? AND idempotency_key = ?",
		user, base+":ai_credit").Scan(&action).Error)
	assert.Equal(t, string(enums.AccessActionFreeTalkStart), action, "the reused row carries the current action")

	type row struct {
		Used     int
		Reserved int
	}
	var r row
	require.NoError(t, db.Raw(
		"SELECT used, reserved FROM usage_counters WHERE user_id = ? AND counter_key = 'ai_credit'", user).Scan(&r).Error)
	assert.Equal(t, 3, r.Used)
	assert.Equal(t, 0, r.Reserved, "no difference strands in reserved")
}

// TestReserveReuseAcrossPeriodBoundary pins Critical 1 against real
// Postgres: a released row from November reused under a December charge
// then committed settles with no ErrCounterDrift. Before the period_key
// rewrite, the row kept its stale key while the counter held the new one,
// so Commit settled against reserved == 0 (permanent 500).
func TestReserveReuseAcrossPeriodBoundary(t *testing.T) {
	db := newIntegrationDB(t)
	svc := accessservices.NewUsageService(
		repositories.NewUsageCounterRepository(db),
		repositories.NewUsageEventRepository(db),
		repositories.NewTransactionManager(db),
		generousLimits{},
	)
	user := uniqueUser(t)
	ctx := context.Background()
	base := fmt.Sprintf("scenario_start:reuse-boundary-%d", time.Now().UnixNano())
	charges := []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}
	p := accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}

	nov := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	res, err := svc.Reserve(ctx, p, accessservices.ActionScenarioStart, charges,
		base, enums.UsageRefTypeConversation, "reuse-boundary", 2*time.Minute, nov, time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res.Status)
	require.NoError(t, svc.Release(ctx, res.ID))

	// December: the same base reuses the November row under the new key.
	dec := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	res2, err := svc.Reserve(ctx, p, accessservices.ActionScenarioStart, charges,
		base, enums.UsageRefTypeConversation, "reuse-boundary", 2*time.Minute, dec, time.UTC)
	require.NoError(t, err)
	require.Equal(t, accessservices.ReservationStatusReserved, res2.Status)

	var periodKey string
	require.NoError(t, db.Raw("SELECT period_key FROM usage_events WHERE user_id = ? AND idempotency_key = ?",
		user, base+":ai_credit").Scan(&periodKey).Error)
	require.Equal(t, "2026-12", periodKey, "the reused row is rewritten under the current key")

	// Commit must settle without drift: the event key and the counter hold agree.
	require.NoError(t, svc.Commit(ctx, res2.ID))

	type row struct {
		PeriodKey string
		Used      int
		Reserved  int
	}
	var rows []row
	require.NoError(t, db.Raw(
		"SELECT period_key, used, reserved FROM usage_counters WHERE user_id = ?", user).Scan(&rows).Error)
	require.NotEmpty(t, rows)
	for _, r := range rows {
		if r.PeriodKey == "2026-12" {
			require.Equal(t, 1, r.Used)
			require.Equal(t, 0, r.Reserved)
		}
	}
}
