package repositories

import (
	"context"
	"time"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// SubscriptionRepository is the DB access layer for the subscriptions table.
// "What access does this user currently have" is answered by GetActiveByUserID;
// the payment flow owns transitioning a row from pending to active/failed via
// UpdateStatus, keyed off the row's own ID (set by SepayService at checkout time).
type SubscriptionRepository interface {
	Create(ctx context.Context, s *models.Subscription) error
	GetByID(ctx context.Context, id string) (*models.Subscription, error)
	GetActiveByUserID(ctx context.Context, userID string) (*models.Subscription, error)
	// GetCoveringByUserID returns the active subscription whose
	// [started_at, expires_at) window contains `at`. For a stacked renewal
	// or mid-cycle upgrade this is the older subscription until it expires,
	// while GetActiveByUserID returns the newest-expiring (plan-winning)
	// row; the quota cycle must stay on the covering row so a plan change
	// does not reset counters mid-cycle. Returns gorm.ErrRecordNotFound
	// when no active row covers `at`.
	GetCoveringByUserID(ctx context.Context, userID string, at time.Time) (*models.Subscription, error)
	// ListActiveByUserID returns every active, unexpired subscription ordered
	// by start time (the covering row first, future stacked rows after) —
	// the user-facing subscription timeline.
	ListActiveByUserID(ctx context.Context, userID string) ([]*models.Subscription, error)
	ListByUserID(ctx context.Context, userID string, limit, offset int) ([]*models.Subscription, error)
	CountByUserID(ctx context.Context, userID string) (int64, error)
	// ListAll/CountAll back the admin-wide subscriptions view (all users).
	// status/plan filter when non-empty; both empty lists everything.
	ListAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string, limit, offset int) ([]*models.Subscription, error)
	CountAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string) (int64, error)
	UpdateStatus(ctx context.Context, id string, status enums.SubscriptionStatus, startedAt, expiresAt *time.Time) error
	// CancelAllActive cancels every active subscription row for the user —
	// stacking (renewal/grant) can leave more than one, and "revoke premium"
	// must clear them all, not just the currently-winning one.
	CancelAllActive(ctx context.Context, userID string) (int64, error)
	// MarkExpired transitions active-but-past-expiry rows to expired so the
	// stored status tells the truth — GetActiveByUserID filters by expires_at,
	// which otherwise leaves dead rows reported 'active' forever (fault F8).
	MarkExpired(ctx context.Context, now time.Time) (int64, error)
	// LockUser takes the per-user activation lock (a transaction-scoped
	// Postgres advisory lock): concurrent activations for the same user
	// (two webhooks for different pending checkouts, or webhook racing
	// Grant) serialize inside the transaction, so the second reads the
	// first's expiry and extends it instead of overwriting it (fault F1).
	// Must be called inside the activation transaction, before
	// GetActiveByUserID. No-op on a nil-tx mock path is the caller's job.
	LockUser(ctx context.Context, userID string) error
	WithTx(tx *gorm.DB) SubscriptionRepository
}

type subscriptionRepository struct {
	db *gorm.DB
}

// NewSubscriptionRepository builds the repository over the shared DB handle.
func NewSubscriptionRepository(db *gorm.DB) SubscriptionRepository {
	return &subscriptionRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *subscriptionRepository) WithTx(tx *gorm.DB) SubscriptionRepository {
	return &subscriptionRepository{db: tx}
}

func (r *subscriptionRepository) Create(ctx context.Context, s *models.Subscription) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *subscriptionRepository) GetByID(ctx context.Context, id string) (*models.Subscription, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.Subscription
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// GetActiveByUserID returns the most recent subscription that is currently
// active and not yet expired, i.e. what GetActive checks against. Returns
// gorm.ErrRecordNotFound when the user has no live subscription.
func (r *subscriptionRepository) GetActiveByUserID(ctx context.Context, userID string) (*models.Subscription, error) {
	var m models.Subscription
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ? AND expires_at > now()", userID, enums.SubscriptionStatusActive).
		Order("expires_at DESC").Order("id DESC").
		First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// GetCoveringByUserID returns the active subscription whose
// [started_at, expires_at) window contains `at`. For a stacked renewal or
// mid-cycle upgrade this is the older subscription until it expires, while
// GetActiveByUserID returns the newest-expiring (plan-winning) row; the
// quota cycle must stay on the covering row so a plan change does not
// reset counters mid-cycle (spec §7.5).
func (r *subscriptionRepository) GetCoveringByUserID(ctx context.Context, userID string, at time.Time) (*models.Subscription, error) {
	var m models.Subscription
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ? AND started_at IS NOT NULL AND started_at <= ? AND expires_at > ?",
			userID, enums.SubscriptionStatusActive, at, at).
		Order("expires_at DESC").Order("id DESC").
		First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *subscriptionRepository) ListActiveByUserID(ctx context.Context, userID string) ([]*models.Subscription, error) {
	out := make([]*models.Subscription, 0)
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND status = ? AND expires_at > now()", userID, enums.SubscriptionStatusActive).
		Order("started_at ASC").Order("expires_at ASC").Order("id ASC").
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *subscriptionRepository) ListByUserID(ctx context.Context, userID string, limit, offset int) ([]*models.Subscription, error) {
	var out []*models.Subscription
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).
		Order("created_at DESC").Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *subscriptionRepository) CountByUserID(ctx context.Context, userID string) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).Model(&models.Subscription{}).Where("user_id = ?", userID).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// scopeAll applies the optional status/plan filters shared by
// ListAll/CountAll.
func scopeAll(db *gorm.DB, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string) *gorm.DB {
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if plan != "" {
		db = db.Where("plan = ?", plan)
	}
	if search != "" {
		db = db.Where("user_id ILIKE ?", "%"+search+"%")
	}
	return db
}

func (r *subscriptionRepository) ListAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string, limit, offset int) ([]*models.Subscription, error) {
	var out []*models.Subscription
	if err := scopeAll(r.db.WithContext(ctx), status, plan, search).
		Order("created_at DESC").Order("id DESC").Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *subscriptionRepository) CountAll(ctx context.Context, status enums.SubscriptionStatus, plan enums.SubscriptionPlan, search string) (int64, error) {
	var n int64
	if err := scopeAll(r.db.WithContext(ctx).Model(&models.Subscription{}), status, plan, search).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *subscriptionRepository) CancelAllActive(ctx context.Context, userID string) (int64, error) {
	res := r.db.WithContext(ctx).Model(&models.Subscription{}).
		Where("user_id = ? AND status = ?", userID, enums.SubscriptionStatusActive).
		Update("status", enums.SubscriptionStatusCancelled)
	return res.RowsAffected, res.Error
}

func (r *subscriptionRepository) MarkExpired(ctx context.Context, now time.Time) (int64, error) {
	res := r.db.WithContext(ctx).Model(&models.Subscription{}).
		Where("status = ? AND expires_at <= ?", enums.SubscriptionStatusActive, now).
		Update("status", enums.SubscriptionStatusExpired)
	return res.RowsAffected, res.Error
}

// LockUser serializes concurrent activations for one user inside the
// caller's transaction (see the interface comment).
func (r *subscriptionRepository) LockUser(ctx context.Context, userID string) error {
	return r.db.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", userID).Error
}

func (r *subscriptionRepository) UpdateStatus(ctx context.Context, id string, status enums.SubscriptionStatus, startedAt, expiresAt *time.Time) error {
	updates := map[string]any{"status": status}
	if startedAt != nil {
		updates["started_at"] = *startedAt
	}
	if expiresAt != nil {
		updates["expires_at"] = *expiresAt
	}
	return r.db.WithContext(ctx).Model(&models.Subscription{}).Where("id = ?", id).Updates(updates).Error
}
