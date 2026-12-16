// Reserve's replay matrix (spec §7.2) — the exactly-once contract. The
// concurrency and SQL behaviors are pinned by the integration suite; these
// mock tests pin the decision logic and error mapping.
package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
)

type fakeLimitSource struct {
	limits map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit
}

func (f fakeLimitSource) LimitsForPlan(ctx context.Context, plan enums.PlanKey) (map[enums.CounterKind]accessservices.Limit, error) {
	return f.limits[plan], nil
}

// secondCounter exercises the generic multi-charge reservation path; the
// single-currency economy has no second production counter.
const secondCounter enums.CounterKind = "legacy_voice"

func voiceCharges() []accessservices.Charge {
	return []accessservices.Charge{
		{Counter: enums.CounterKindAICredit, Amount: 1},
		{Counter: secondCounter, Amount: 1},
	}
}

func eventRows(reservationID, userID string, status enums.UsageEventStatus) []*models.UsageEvent {
	return []*models.UsageEvent{
		{ID: "00000000-0000-0000-0000-0000000000e1", ReservationID: reservationID, UserID: userID,
			CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Amount: 1,
			Status: status, IdempotencyKey: "conversation:00000000-0000-0000-0000-0000000000f1:ai_credit"},
		{ID: "00000000-0000-0000-0000-0000000000e2", ReservationID: reservationID, UserID: userID,
			CounterKey: secondCounter, PeriodKey: "2026-11", Amount: 1,
			Status: status, IdempotencyKey: "conversation:00000000-0000-0000-0000-0000000000f1:legacy_voice"},
	}
}

func TestReserveReplayMatrix(t *testing.T) {
	const (
		user   = "user_1"
		convID = "00000000-0000-0000-0000-0000000000f1"
	)
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		existing    []*models.UsageEvent
		wantStatus  accessservices.ReservationStatus
		wantErrCode string
		wantErrStat int
	}{
		{
			name:       "committed events replay as committed, no new charge",
			existing:   eventRows("00000000-0000-0000-0000-0000000000aa", user, enums.UsageEventStatusCommitted),
			wantStatus: accessservices.ReservationStatusCommitted,
		},
		{
			name:        "unexpired reserved events report in progress",
			existing:    eventRows("00000000-0000-0000-0000-0000000000ab", user, enums.UsageEventStatusReserved),
			wantStatus:  accessservices.ReservationStatusInProgress,
			wantErrCode: "in_progress", wantErrStat: 409,
		},
		{
			name:       "released events are reused and re-reserved",
			existing:   eventRows("00000000-0000-0000-0000-0000000000ac", user, enums.UsageEventStatusReleased),
			wantStatus: accessservices.ReservationStatusReserved,
		},
		{
			name:       "expired events are reused and re-reserved",
			existing:   eventRows("00000000-0000-0000-0000-0000000000ad", user, enums.UsageEventStatusExpired),
			wantStatus: accessservices.ReservationStatusReserved,
		},
		{
			name:       "no existing rows reserve fresh",
			existing:   nil,
			wantStatus: accessservices.ReservationStatusReserved,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			tx := fakeTxManager{}
			svc := accessservices.NewUsageService(counters, events, tx, fakeLimitSource{
				limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
					enums.PlanKeyFree: {
						enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth},
						secondCounter:             {Enabled: true, Value: 3, Period: enums.UsagePeriodMonth},
					},
				},
			})

			counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, user, mock.Anything).Return(tt.existing, nil).Once()

			if tt.wantStatus == accessservices.ReservationStatusReserved {
				for _, e := range tt.existing {
					events.EXPECT().ReuseAsReserved(mock.Anything, e.ID, mock.Anything, accessservices.ActionFreeTalkStart, 1, "2026-11", mock.Anything).Return(true, nil).Once()
				}
				missing := 2 - len(tt.existing)
				for i := 0; i < missing; i++ {
					events.EXPECT().Insert(mock.Anything, mock.Anything).Return(nil).Once()
				}
				counters.EXPECT().Reserve(mock.Anything, user, enums.CounterKindAICredit, "2026-11", 1, 15).Return(true, nil).Once()
				counters.EXPECT().Reserve(mock.Anything, user, secondCounter, "2026-11", 1, 3).Return(true, nil).Once()
			}

			res, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: user, Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, voiceCharges(),
				"conversation:"+convID, enums.UsageRefTypeConversation, convID, 2*time.Minute, fixedNow, time.UTC)
			if tt.wantErrCode != "" {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErrStat, appErr.Status)
				assert.Equal(t, tt.wantErrCode, appErr.Code)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantStatus, res.Status)
		})
	}
}

func TestReserveDeniesInsufficientCredits(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
		limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
			enums.PlanKeyFree: {
				enums.CounterKindAICredit: {Enabled: true, Value: 1, Period: enums.UsagePeriodMonth},
			},
		},
	})
	const base = "conversation:00000000-0000-0000-0000-0000000000f2"
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(nil, nil).Once()
	events.EXPECT().Insert(mock.Anything, mock.Anything).Return(nil).Once()
	counters.EXPECT().Reserve(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-11", 5, 1).Return(false, nil).Once()
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Used: 1, Reserved: 0},
	}, nil).Once()

	_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}},
		base, enums.UsageRefTypeConversation, "00000000-0000-0000-0000-0000000000f2",
		2*time.Minute, fixedNow, time.UTC)

	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, 429, appErr.Status)
	assert.Equal(t, common.CodeInsufficientCredits, appErr.Code)
	details, ok := appErr.Details.(map[string]any)
	require.True(t, ok, "denials carry a Details payload")
	assert.Equal(t, 5, details["required"], "the limiting charge amount is reported")
	assert.Equal(t, 1, details["limit"])
	assert.Equal(t, 1, details["used"])
	assert.Equal(t, 0, details["remaining"])
	assert.NotNil(t, details["resetAt"])
}

func TestReserveDenialReportsEffectiveLimitWithGrant(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
		limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
			enums.PlanKeyFree: {
				enums.CounterKindAICredit: {Enabled: true, Value: 1, Period: enums.UsagePeriodMonth},
			},
		},
	})
	const base = "conversation:00000000-0000-0000-0000-0000000000f3"
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(nil, nil).Once()
	events.EXPECT().Insert(mock.Anything, mock.Anything).Return(nil).Once()
	counters.EXPECT().Reserve(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-11", 5, 1).Return(false, nil).Once()
	counters.EXPECT().ListByUser(mock.Anything, "user_1").Return([]*models.UsageCounter{
		{UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Used: 1, Reserved: 0, Granted: 2},
	}, nil).Once()

	_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart,
		[]accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 5}},
		base, enums.UsageRefTypeConversation, "00000000-0000-0000-0000-0000000000f3",
		2*time.Minute, fixedNow, time.UTC)

	appErr := requireAppError(t, err, 429)
	details, ok := appErr.Details.(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 3, details["limit"], "limit includes the current-period grant")
	assert.Equal(t, 1, details["used"])
	assert.Equal(t, 2, details["remaining"])
}

func TestCommitIsIdempotent(t *testing.T) {
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
	settled := eventRows("00000000-0000-0000-0000-0000000000ba", "user_1", enums.UsageEventStatusReserved)
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().SettleReserved(mock.Anything, "00000000-0000-0000-0000-0000000000ba", enums.UsageEventStatusCommitted).
		Return(settled, nil).Once()
	for _, e := range settled {
		counters.EXPECT().Commit(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).Return(nil).Once()
	}
	require.NoError(t, svc.Commit(context.Background(), "00000000-0000-0000-0000-0000000000ba"))

	// Second commit: zero rows settle, no counter write happens.
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().SettleReserved(mock.Anything, "00000000-0000-0000-0000-0000000000ba", enums.UsageEventStatusCommitted).
		Return(nil, nil).Once()
	require.NoError(t, svc.Commit(context.Background(), "00000000-0000-0000-0000-0000000000ba"),
		"double commit must be a silent no-op (spec §7.1)")
}

func TestReleaseDropsHolds(t *testing.T) {
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
	released := eventRows("00000000-0000-0000-0000-0000000000bb", "user_1", enums.UsageEventStatusReserved)
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().SettleReserved(mock.Anything, "00000000-0000-0000-0000-0000000000bb", enums.UsageEventStatusReleased).
		Return(released, nil).Once()
	for _, e := range released {
		counters.EXPECT().Release(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).Return(nil).Once()
	}
	require.NoError(t, svc.Release(context.Background(), "00000000-0000-0000-0000-0000000000bb"))
}

func TestReserveFailsClosedOnStoreError(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).
		Return(nil, gorm.ErrInvalidDB).Once()
	_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, voiceCharges(),
		"conversation:00000000-0000-0000-0000-0000000000f3", enums.UsageRefTypeConversation,
		"00000000-0000-0000-0000-0000000000f3", 2*time.Minute, fixedNow, time.UTC)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 503, appErr.Status, "paid AI fails closed when the usage store is down (spec §12)")
	require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
}

// A settle whose counter row never moved reports drift as a 500 (fault
// F6): the ledger moved but no counter did, and a human must reconcile.
// Plain store failures keep the 503 fail-closed mapping (spec §12).
func TestSettleDriftMapsToInternal(t *testing.T) {
	const reservation = "00000000-0000-0000-0000-0000000000ba"
	const user = "user_1"
	const base = "conversation:00000000-0000-0000-0000-0000000000f1"
	rows := eventRows(reservation, user, enums.UsageEventStatusReserved)
	first := rows[0]

	tests := []struct {
		name  string
		setup func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository)
		call  func(svc *accessservices.UsageService) error
		want  int
	}{
		{
			name: "commit drift is a 500",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().SettleReserved(mock.Anything, reservation, enums.UsageEventStatusCommitted).
					Return(rows, nil).Once()
				counters.EXPECT().Commit(mock.Anything, first.UserID, first.CounterKey, first.PeriodKey, first.Amount).
					Return(repositories.ErrCounterDrift).Once()
			},
			call: func(svc *accessservices.UsageService) error {
				return svc.Commit(context.Background(), reservation)
			},
			want: http.StatusInternalServerError,
		},
		{
			name: "release drift is a 500",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().SettleReserved(mock.Anything, reservation, enums.UsageEventStatusReleased).
					Return(rows, nil).Once()
				counters.EXPECT().Release(mock.Anything, first.UserID, first.CounterKey, first.PeriodKey, first.Amount).
					Return(repositories.ErrCounterDrift).Once()
			},
			call: func(svc *accessservices.UsageService) error {
				return svc.Release(context.Background(), reservation)
			},
			want: http.StatusInternalServerError,
		},
		{
			name: "release by base drift is a 500",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().SettleReservedByKeys(mock.Anything, user, []string{base + ":ai_credit"}, enums.UsageEventStatusReleased).
					Return(rows, nil).Once()
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				counters.EXPECT().Release(mock.Anything, first.UserID, first.CounterKey, first.PeriodKey, first.Amount).
					Return(repositories.ErrCounterDrift).Once()
			},
			call: func(svc *accessservices.UsageService) error {
				return svc.ReleaseByBase(context.Background(), user, base)
			},
			want: http.StatusInternalServerError,
		},
		{
			name: "commit store error stays a 503",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().SettleReserved(mock.Anything, reservation, enums.UsageEventStatusCommitted).
					Return(rows, nil).Once()
				counters.EXPECT().Commit(mock.Anything, first.UserID, first.CounterKey, first.PeriodKey, first.Amount).
					Return(errors.New("counter down")).Once()
			},
			call: func(svc *accessservices.UsageService) error {
				return svc.Commit(context.Background(), reservation)
			},
			want: http.StatusServiceUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
			tt.setup(counters, events)
			requireAppError(t, tt.call(svc), tt.want)
		})
	}
}

// fakeTxManager runs the fn against a nil *gorm.DB; the mock repos ignore it.
type fakeTxManager struct{}

func (fakeTxManager) Run(ctx context.Context, fn func(tx *gorm.DB) error) error { return fn(nil) }

// Reserve reuse guards (spec §7.2): the locked rows must form a whole group
// in a reusable state. Partial groups, mixed committed/sibling states, and
// reuses that move nothing all fail closed with 503 — never a duplicate
// insert, never a half-charged group.
func TestReserveReuseGuardsFailClosed(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	newSvc := func(t *testing.T, counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) *accessservices.UsageService {
		t.Helper()
		return accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
			limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
				enums.PlanKeyFree: {
					enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth},
					secondCounter:             {Enabled: true, Value: 3, Period: enums.UsagePeriodMonth},
				},
			},
		})
	}
	reserve := func(t *testing.T, svc *accessservices.UsageService) error {
		t.Helper()
		_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, voiceCharges(),
			"conversation:00000000-0000-0000-0000-0000000000f1", enums.UsageRefTypeConversation,
			"00000000-0000-0000-0000-0000000000f1", 2*time.Minute, fixedNow, time.UTC)
		return err
	}

	tests := []struct {
		name  string
		setup func(*repomocks.MockUsageCounterRepository, *repomocks.MockUsageEventRepository)
	}{
		{
			name: "partial group fails closed",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				// One of two keys present: a crash cannot produce this.
				events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).
					Return(eventRows("00000000-0000-0000-0000-0000000000ac", "user_1", enums.UsageEventStatusReleased)[:1], nil).Once()
			},
		},
		{
			name: "mixed committed and released fails closed",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				rows := eventRows("00000000-0000-0000-0000-0000000000ac", "user_1", enums.UsageEventStatusReleased)
				rows[0].Status = enums.UsageEventStatusCommitted
				events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).
					Return(rows, nil).Once()
			},
		},
		{
			name: "reuse that moves nothing fails closed",
			setup: func(counters *repomocks.MockUsageCounterRepository, events *repomocks.MockUsageEventRepository) {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				events.EXPECT().WithTx(mock.Anything).Return(events).Once()
				events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).
					Return(eventRows("00000000-0000-0000-0000-0000000000ac", "user_1", enums.UsageEventStatusReleased), nil).Once()
				// A concurrent settle moved the row first: nothing reusable.
				events.EXPECT().ReuseAsReserved(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(false, nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			tt.setup(counters, events)
			err := reserve(t, newSvc(t, counters, events))
			appErr := &common.AppError{}
			require.ErrorAs(t, err, &appErr)
			require.Equal(t, 503, appErr.Status, "inconsistent reservation state fails closed")
			require.Equal(t, common.CodePolicyUnavailable, appErr.Code)
		})
	}
}

// A duplicate idempotency insert means a concurrent Reserve won the same key:
// the loser reports in_progress (409), not a store outage.
func TestReserveDuplicateInsertReportsInProgress(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
		limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
			enums.PlanKeyFree: {
				enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth},
				secondCounter:             {Enabled: true, Value: 3, Period: enums.UsagePeriodMonth},
			},
		},
	})
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(nil, nil).Once()
	dupErr := &pgconn.PgError{Code: "23505", Message: `duplicate key value violates unique constraint "usage_events_user_id_idem"`}
	events.EXPECT().Insert(mock.Anything, mock.Anything).Return(dupErr).Once()

	_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, voiceCharges(),
		"conversation:00000000-0000-0000-0000-0000000000f1", enums.UsageRefTypeConversation,
		"00000000-0000-0000-0000-0000000000f1", 2*time.Minute, fixedNow, time.UTC)
	appErr := &common.AppError{}
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Status)
	require.Equal(t, "in_progress", appErr.Code)
}

// CommitTx settles one group over the caller's handle: no nested
// transaction, per-row counter commits through the joined repos.
func TestCommitTxSettlesGroup(t *testing.T) {
	tests := []struct {
		name    string
		settled []*models.UsageEvent
		wantErr bool
	}{
		{name: "settles each row through the joined counters"},
		{name: "empty settle is a silent no-op", settled: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
			settled := tt.settled
			if settled == nil && !tt.wantErr {
				settled = eventRows("00000000-0000-0000-0000-0000000000ba", "user_1", enums.UsageEventStatusReserved)
				if tt.name == "empty settle is a silent no-op" {
					settled = nil
				}
			}
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().SettleReserved(mock.Anything, "00000000-0000-0000-0000-0000000000ba", enums.UsageEventStatusCommitted).
				Return(settled, nil).Once()
			for _, e := range settled {
				counters.EXPECT().Commit(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).Return(nil).Once()
			}
			require.NoError(t, svc.CommitTx(context.Background(), nil, "00000000-0000-0000-0000-0000000000ba"))
		})
	}
}

// The sweeper settles expiry atomically: expiry transition plus every
// counter release in ONE tx, count only on success — except that a
// per-row counter drift is logged and skipped (not rolled back) so one
// drifted row cannot wedge the batch; any other store error still rolls
// back the whole sweep.
func TestSweepExpiredIsAtomic(t *testing.T) {
	tests := []struct {
		name       string
		rows       []*models.UsageEvent
		releaseEr  error
		driftFirst bool
		want       int
		wantErr    int
	}{
		{
			name: "releases every expired hold in one tx",
			rows: eventRows("00000000-0000-0000-0000-0000000000cc", "user_1", enums.UsageEventStatusExpired),
			want: 2,
		},
		{
			name:      "counter failure rolls back the whole sweep",
			rows:      eventRows("00000000-0000-0000-0000-0000000000cc", "user_1", enums.UsageEventStatusExpired),
			releaseEr: errors.New("counter down"),
			wantErr:   503,
		},
		{
			name:       "drifted row is skipped, the rest still settle",
			rows:       eventRows("00000000-0000-0000-0000-0000000000cc", "user_1", enums.UsageEventStatusExpired),
			driftFirst: true,
			want:       2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().ReleaseExpired(mock.Anything, mock.Anything, mock.Anything).Return(tt.rows, nil).Once()
			if tt.releaseEr != nil {
				counters.EXPECT().Release(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(tt.releaseEr).Once()
			} else if tt.driftFirst {
				require.GreaterOrEqual(t, len(tt.rows), 2, "the drift-skip case needs at least two rows")
				counters.EXPECT().Release(mock.Anything, tt.rows[0].UserID, tt.rows[0].CounterKey, tt.rows[0].PeriodKey, tt.rows[0].Amount).
					Return(repositories.ErrCounterDrift).Once()
				for _, e := range tt.rows[1:] {
					counters.EXPECT().Release(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).Return(nil).Once()
				}
			} else {
				for _, e := range tt.rows {
					counters.EXPECT().Release(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).Return(nil).Once()
				}
			}
			got, err := svc.SweepExpired(context.Background())
			if tt.wantErr != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantErr, appErr.Status)
				require.Equal(t, 0, got, "a failed sweep reports no count")
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCommitByBaseTx(t *testing.T) {
	const (
		user = "user_1"
		base = "conversation:00000000-0000-0000-0000-0000000000f1"
	)
	tests := []struct {
		name       string
		rows       []*models.UsageEvent
		settleErr  error
		counterErr error
		wantErr    bool
	}{
		{
			name: "commits every returned row",
			rows: eventRows("res-1", user, enums.UsageEventStatusCommitted)[:1],
		},
		{
			name:      "settle error fails the transaction",
			settleErr: errors.New("db down"),
			wantErr:   true,
		},
		{
			name:       "counter error fails the transaction",
			rows:       eventRows("res-1", user, enums.UsageEventStatusCommitted)[:1],
			counterErr: errors.New("counter down"),
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := repomocks.NewMockUsageEventRepository(t)
			counters := repomocks.NewMockUsageCounterRepository(t)
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{})

			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().SettleReservedByKeys(mock.Anything, user, []string{base + ":ai_credit"}, enums.UsageEventStatusCommitted).
				Return(tt.rows, tt.settleErr).Once()
			if tt.settleErr == nil {
				counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
				for _, e := range tt.rows {
					counters.EXPECT().Commit(mock.Anything, e.UserID, e.CounterKey, e.PeriodKey, e.Amount).
						Return(tt.counterErr).Once()
				}
			}
			_, err := svc.CommitByBaseTx(context.Background(), nil, user, base)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

// TestReserveWritesActionOnEvents pins the Task 3 ledger contract: freshly
// inserted event rows carry the reserving action.
func TestReserveWritesActionOnEvents(t *testing.T) {
	fixedNow := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	counters := repomocks.NewMockUsageCounterRepository(t)
	events := repomocks.NewMockUsageEventRepository(t)
	svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
		limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
			enums.PlanKeyFree: {
				enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth},
				secondCounter:             {Enabled: true, Value: 3, Period: enums.UsagePeriodMonth},
			},
		},
	})
	counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
	events.EXPECT().WithTx(mock.Anything).Return(events).Once()
	events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(nil, nil).Once()
	events.EXPECT().Insert(mock.Anything, mock.MatchedBy(func(e *models.UsageEvent) bool {
		return e.Action == enums.AccessActionFreeTalkStart
	})).Return(nil).Twice()
	counters.EXPECT().Reserve(mock.Anything, "user_1", enums.CounterKindAICredit, "2026-11", 1, 15).Return(true, nil).Once()
	counters.EXPECT().Reserve(mock.Anything, "user_1", secondCounter, "2026-11", 1, 3).Return(true, nil).Once()

	_, err := svc.Reserve(context.Background(), accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}, accessservices.ActionFreeTalkStart, voiceCharges(),
		"conversation:00000000-0000-0000-0000-0000000000f1", enums.UsageRefTypeConversation,
		"00000000-0000-0000-0000-0000000000f1", 2*time.Minute, fixedNow, time.UTC)
	require.NoError(t, err)
}

// TestReserveWritesCycleKeyedEvents pins the F2 Reserve write path: a paid
// principal's event rows and counter holds cut the subscription-cycle key,
// while a free principal keeps the calendar key.
func TestReserveWritesCycleKeyedEvents(t *testing.T) {
	anchor := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	fixedNow := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	singleCharge := []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}
	tests := []struct {
		name      string
		p         accessservices.Principal
		plan      enums.PlanKey
		wantKey   string
		wantLimit int
	}{
		{
			name:      "paid principal writes the cycle key",
			p:         accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M, SubID: "sub-9", CycleAnchor: anchor},
			plan:      enums.PlanKey1M,
			wantKey:   "sub:sub-9:0",
			wantLimit: 100,
		},
		{
			name:      "free principal keeps the calendar key",
			p:         accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			plan:      enums.PlanKeyFree,
			wantKey:   "2026-12",
			wantLimit: 15,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{
				limits: map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
					enums.PlanKeyFree: {enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth}},
					enums.PlanKey1M:   {enums.CounterKindAICredit: {Enabled: true, Value: 100, Period: enums.UsagePeriodMonth}},
				},
			})
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(nil, nil).Once()
			events.EXPECT().Insert(mock.Anything, mock.MatchedBy(func(e *models.UsageEvent) bool {
				return e.PeriodKey == tt.wantKey
			})).Return(nil).Once()
			counters.EXPECT().Reserve(mock.Anything, "user_1", enums.CounterKindAICredit, tt.wantKey, 1, tt.wantLimit).Return(true, nil).Once()

			_, err := svc.Reserve(context.Background(), tt.p, accessservices.ActionFreeTalkStart, singleCharge,
				"conversation:00000000-0000-0000-0000-0000000000f9", enums.UsageRefTypeConversation,
				"00000000-0000-0000-0000-0000000000f9", 2*time.Minute, fixedNow, time.UTC)
			require.NoError(t, err)
		})
	}
}

// TestReserveReuseCutsCurrentPeriodKey pins Critical 1: a released row from
// an older period (calendar rollover, or a cycled principal under a new
// SubID) is reused under the CURRENT period key — the rewrite and the
// counter hold must agree, or Commit would settle against a key where
// reserved == 0 (ErrCounterDrift, permanent 500).
func TestReserveReuseCutsCurrentPeriodKey(t *testing.T) {
	singleCharge := []accessservices.Charge{{Counter: enums.CounterKindAICredit, Amount: 1}}
	tests := []struct {
		name     string
		now      time.Time
		existing []*models.UsageEvent
		paid     bool
		base     string
		wantKey  string
	}{
		{
			name: "calendar rollover reuses under the new month",
			now:  time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
			existing: []*models.UsageEvent{
				{ID: "00000000-0000-0000-0000-0000000000e7", ReservationID: "00000000-0000-0000-0000-0000000000aa",
					UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "2026-11", Amount: 1,
					Status: enums.UsageEventStatusReleased, IdempotencyKey: "conversation:00000000-0000-0000-0000-0000000000f7:ai_credit"},
			},
			base:    "conversation:00000000-0000-0000-0000-0000000000f7",
			wantKey: "2026-12",
		},
		{
			name: "cycled principal reuses under the new sub cycle key",
			now:  time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
			existing: []*models.UsageEvent{
				{ID: "00000000-0000-0000-0000-0000000000e8", ReservationID: "00000000-0000-0000-0000-0000000000ab",
					UserID: "user_1", CounterKey: enums.CounterKindAICredit, PeriodKey: "sub:sub-old:3", Amount: 1,
					Status: enums.UsageEventStatusReleased, IdempotencyKey: "conversation:00000000-0000-0000-0000-0000000000f8:ai_credit"},
			},
			paid:    true,
			base:    "conversation:00000000-0000-0000-0000-0000000000f8",
			wantKey: "sub:sub-new:0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counters := repomocks.NewMockUsageCounterRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			p := accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree}
			wantLimit := 15
			limits := map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
				enums.PlanKeyFree: {enums.CounterKindAICredit: {Enabled: true, Value: 15, Period: enums.UsagePeriodMonth}},
			}
			if tt.paid {
				anchor := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
				p = accessservices.Principal{UserID: "user_1", Plan: enums.PlanKey1M, SubID: "sub-new", CycleAnchor: anchor}
				wantLimit = 100
				limits = map[enums.PlanKey]map[enums.CounterKind]accessservices.Limit{
					enums.PlanKey1M: {enums.CounterKindAICredit: {Enabled: true, Value: 100, Period: enums.UsagePeriodMonth}},
				}
			}
			svc := accessservices.NewUsageService(counters, events, fakeTxManager{}, fakeLimitSource{limits: limits})
			counters.EXPECT().WithTx(mock.Anything).Return(counters).Once()
			events.EXPECT().WithTx(mock.Anything).Return(events).Once()
			events.EXPECT().ListByIdempotencyKeysForUpdate(mock.Anything, "user_1", mock.Anything).Return(tt.existing, nil).Once()
			events.EXPECT().ReuseAsReserved(mock.Anything, tt.existing[0].ID, mock.Anything, accessservices.ActionFreeTalkStart, 1, tt.wantKey, mock.Anything).
				Return(true, nil).Once()
			counters.EXPECT().Reserve(mock.Anything, "user_1", enums.CounterKindAICredit, tt.wantKey, 1, wantLimit).Return(true, nil).Once()

			_, err := svc.Reserve(context.Background(), p, accessservices.ActionFreeTalkStart, singleCharge,
				tt.base, enums.UsageRefTypeConversation, "00000000-0000-0000-0000-0000000000f7",
				2*time.Minute, tt.now, time.UTC)
			require.NoError(t, err)
		})
	}
}
