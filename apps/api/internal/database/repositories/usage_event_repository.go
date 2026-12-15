package repositories

import (
	"context"
	"time"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UsageEventRepository owns the audit ledger's writes and the reservation
// lookups (spec §7.1-7.2). All methods here run inside the caller's
// transaction during Reserve/Commit/Release; ListByIdempotencyKeysForUpdate
// takes row locks so same-key reserves serialize.
type UsageEventRepository interface {
	ListByIdempotencyKeysForUpdate(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error)
	Insert(ctx context.Context, m *models.UsageEvent) error
	// ReuseAsReserved transitions a released/expired row back to reserved
	// under a new reservation id with a fresh lease (spec §7.2 reuse path).
	// It also rewrites action/amount/period_key to the current charge: an
	// admin price change between release and retry must not strand the
	// difference in reserved when CommitTx later settles the row's amount,
	// and a period or subscription-cycle change between release and retry
	// must not settle against the row's stale key (ErrCounterDrift).
	// It reports whether exactly one row moved: false means the row was not
	// in a reusable state (already settled or concurrently reused) and the
	// caller must fail closed, never insert a duplicate.
	ReuseAsReserved(ctx context.Context, id, reservationID string, action enums.AccessAction, amount int, periodKey string, expiresAt time.Time) (bool, error)
	// SettleReserved transitions every reserved row of one reservation to
	// the target status, returning the settled rows so the caller adjusts
	// counters per (counter, period, amount). There is intentionally no
	// expires_at predicate: the lease check lives in the Reserve replay
	// semantics (via ListByIdempotencyKeysForUpdate) and the sweeper owns
	// expiry through ReleaseExpired.
	SettleReserved(ctx context.Context, reservationID string, status enums.UsageEventStatus) ([]*models.UsageEvent, error)
	// SettleReservedByKeys settles one user's reserved rows matched by
	// idempotency key. The voice charge is committed at the live
	// transition, where only the conversation base is known — not the
	// reservation id — so this is the by-base counterpart of SettleReserved.
	// It only moves rows still in 'reserved', making a duplicate call a
	// no-op. Returns the settled rows so the caller adjusts counters.
	SettleReservedByKeys(ctx context.Context, userID string, keys []string, status enums.UsageEventStatus) ([]*models.UsageEvent, error)
	// ReleaseExpired transitions expired reserved rows to expired (SKIP
	// LOCKED, batched), returning them for the counter decrement.
	ReleaseExpired(ctx context.Context, before time.Time, limit int) ([]*models.UsageEvent, error)
	// HasCommitted reports whether any of the keys has a committed event —
	// the per-turn analysis "was this session paid" guard.
	HasCommitted(ctx context.Context, userID string, keys []string) (bool, error)
	// GetByRef returns the newest event for one reference (the voice
	// conversation ledger survives Finalize deleting an empty conversation).
	GetByRef(ctx context.Context, refType enums.UsageRefType, refID string) (*models.UsageEvent, error)
	// RefundCommitted releases committed rows for the given idempotency keys
	// (spec §8.1 engine-loss refund): the engine forgot a session the meter
	// already settled, so the charge is returned without deleting the audit
	// rows. Returns the refunded rows so the caller can counter-refund each.
	RefundCommitted(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error)
	// ListCommittedByKeys returns the user's still-committed rows for the
	// given idempotency keys, locking them (FOR UPDATE) — the refund path
	// reads the reversible amount before flipping anything, so a
	// nothing-to-refund is a no-op, never a reversed charge with no returned
	// credit. The lock serializes concurrent refunds of the same charge:
	// under READ COMMITTED a racing transaction blocks on the lock, then
	// re-evaluates the status predicate against the updated row and sees
	// zero committed rows.
	ListCommittedByKeys(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error)
	// ListByUser returns the most recent events for one user, newest first
	// (constant query backing the admin usage lookup).
	ListByUser(ctx context.Context, userID string, limit int) ([]*models.UsageEvent, error)
	// ListHistory returns one page of the caller's events matching the filter,
	// newest first (backing GET /premium/usage history).
	ListHistory(ctx context.Context, userID string, f UsageEventFilter) ([]*models.UsageEvent, error)
	// CountHistory is the matching history page total.
	CountHistory(ctx context.Context, userID string, f UsageEventFilter) (int64, error)
	WithTx(tx *gorm.DB) UsageEventRepository
}

type usageEventRepository struct{ db *gorm.DB }

func NewUsageEventRepository(db *gorm.DB) UsageEventRepository {
	return &usageEventRepository{db: db}
}

func (r *usageEventRepository) WithTx(tx *gorm.DB) UsageEventRepository {
	return &usageEventRepository{db: tx}
}

func (r *usageEventRepository) ListByIdempotencyKeysForUpdate(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	if len(keys) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND idempotency_key IN ?", userID, keys).
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) Insert(ctx context.Context, m *models.UsageEvent) error {
	return r.db.WithContext(ctx).Create(m).Error
}

func (r *usageEventRepository) ReuseAsReserved(ctx context.Context, id, reservationID string, action enums.AccessAction, amount int, periodKey string, expiresAt time.Time) (bool, error) {
	res := r.db.WithContext(ctx).Exec(`
UPDATE usage_events
SET status = 'reserved', action = ?, amount = ?, reservation_id = ?, period_key = ?, expires_at = ?, settled_at = NULL
WHERE id = ? AND status IN ('released', 'expired')`,
		string(action), amount, reservationID, periodKey, expiresAt, id)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (r *usageEventRepository) SettleReserved(ctx context.Context, reservationID string, status enums.UsageEventStatus) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	err := r.db.WithContext(ctx).Raw(`
UPDATE usage_events
SET status = ?, settled_at = now()
WHERE reservation_id = ? AND status = 'reserved'
RETURNING *`, string(status), reservationID).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) SettleReservedByKeys(ctx context.Context, userID string, keys []string, status enums.UsageEventStatus) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	if len(keys) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).Raw(`
UPDATE usage_events
SET status = ?, settled_at = now()
WHERE user_id = ? AND idempotency_key IN ? AND status = 'reserved'
RETURNING *`, string(status), userID, keys).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) ReleaseExpired(ctx context.Context, before time.Time, limit int) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	err := r.db.WithContext(ctx).Raw(`
UPDATE usage_events
SET status = 'expired', settled_at = now()
WHERE id IN (
    SELECT id FROM usage_events
    WHERE status = 'reserved' AND expires_at < ?
    ORDER BY expires_at
    LIMIT ?
    FOR UPDATE SKIP LOCKED
)
RETURNING *`, before, limit).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) HasCommitted(ctx context.Context, userID string, keys []string) (bool, error) {
	if len(keys) == 0 {
		return false, nil
	}
	var n int64
	err := r.db.WithContext(ctx).Model(&models.UsageEvent{}).
		Where("user_id = ? AND idempotency_key IN ? AND status = ?", userID, keys, enums.UsageEventStatusCommitted).
		Count(&n).Error
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *usageEventRepository) GetByRef(ctx context.Context, refType enums.UsageRefType, refID string) (*models.UsageEvent, error) {
	var m models.UsageEvent
	if err := r.db.WithContext(ctx).
		Where("ref_type = ? AND ref_id = ?", refType, refID).
		Order("created_at DESC").
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *usageEventRepository) RefundCommitted(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	if len(keys) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).Raw(`
UPDATE usage_events
SET status = 'released', settled_at = now()
WHERE user_id = ? AND idempotency_key IN ? AND status = 'committed'
RETURNING *`, userID, keys).Scan(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) ListCommittedByKeys(ctx context.Context, userID string, keys []string) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	if len(keys) == 0 {
		return out, nil
	}
	err := r.db.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND idempotency_key IN ? AND status = ?", userID, keys, enums.UsageEventStatusCommitted).
		Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) ListByUser(ctx context.Context, userID string, limit int) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// UsageEventFilter is the usage-history predicate. Statuses is the set the
// page includes; action/date narrow it further.
type UsageEventFilter struct {
	Statuses []enums.UsageEventStatus
	Action   enums.AccessAction
	From     *time.Time
	To       *time.Time
	Limit    int
	Offset   int
}

func applyUsageEventFilters(q *gorm.DB, f UsageEventFilter) *gorm.DB {
	if len(f.Statuses) > 0 {
		q = q.Where("status IN ?", f.Statuses)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if f.From != nil {
		q = q.Where("created_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("created_at <= ?", *f.To)
	}
	return q
}

func (r *usageEventRepository) ListHistory(ctx context.Context, userID string, f UsageEventFilter) ([]*models.UsageEvent, error) {
	out := make([]*models.UsageEvent, 0)
	q := applyUsageEventFilters(r.db.WithContext(ctx).Model(&models.UsageEvent{}).Where("user_id = ?", userID), f)
	if err := q.
		Order("created_at DESC").
		Order("id DESC").
		Limit(f.Limit).
		Offset(f.Offset).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *usageEventRepository) CountHistory(ctx context.Context, userID string, f UsageEventFilter) (int64, error) {
	var n int64
	q := applyUsageEventFilters(r.db.WithContext(ctx).Model(&models.UsageEvent{}).Where("user_id = ?", userID), f)
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}
