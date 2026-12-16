package repositories

import (
	"context"
	"time"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserVocabularyRepository is the DB access layer for the user_vocabulary table.
//
// The read surface arrives with the module that needs it: the vocabulary
// module now queries this table, so the methods below are declared.
type UserVocabularyRepository interface {
	ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, error)
	Get(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error)
	CountByUser(ctx context.Context, userID string) (int64, error)
	// ListDueReviewState / ListDueNew split the due queue by lifecycle so the
	// service can spend the day's new-card budget without a wall of new cards
	// ever crowding due review cards out of the served window.
	ListDueReviewState(ctx context.Context, userID string, limit int) ([]*models.UserVocabulary, error)
	ListDueNew(ctx context.Context, userID string, limit int) ([]*models.UserVocabulary, error)
	// CountDueByLifecycle splits the due set into the three lifecycle
	// buckets (new / learning+relearning / review), all bounded by
	// `dueBefore` — the study-day end. The learning bucket therefore counts
	// steps landing later TODAY (Anki shows them in red immediately), not
	// only strictly-due-now ones.
	CountDueByLifecycle(ctx context.Context, userID string, dueBefore time.Time) (newCount, learningCount, reviewCount int64, err error)
	// ListGradedSince lists the caller's words with at least one review log
	// inside [since, now], most recent grade first — the empty session's
	// "learned today" list. The join lives here; the service never glues
	// logs to cards by hand.
	ListGradedSince(ctx context.Context, userID string, since time.Time, limit int) ([]*models.UserVocabulary, error)
	// ListByItemIDs loads an explicit set of the caller's rows with their
	// dictionary content attached — the relearn batch's source. Order is not
	// preserved by SQL; the service restores the requested order.
	ListByItemIDs(ctx context.Context, userID string, itemIDs []string) ([]*models.UserVocabulary, error)
	Upsert(ctx context.Context, u *models.UserVocabulary) error
	// ApplyReview persists one grade atomically: the card row's new FSRS
	// state plus the review log row. Repos do not run business rules; this
	// exists purely so the two writes land together or not at all.
	ApplyReview(ctx context.Context, u *models.UserVocabulary, log *models.VocabularyReviewLog) error
	UpdateNote(ctx context.Context, userID, itemID string, note *string) error
	FillNoteIfNull(ctx context.Context, userID, itemID string, note *string) error
	Delete(ctx context.Context, userID, itemID string) error
	WithTx(tx *gorm.DB) UserVocabularyRepository
}

type userVocabularyRepository struct {
	db *gorm.DB
}

// NewUserVocabularyRepository builds the repository over the shared DB handle.
func NewUserVocabularyRepository(db *gorm.DB) UserVocabularyRepository {
	return &userVocabularyRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *userVocabularyRepository) WithTx(tx *gorm.DB) UserVocabularyRepository {
	return &userVocabularyRepository{db: tx}
}

func (r *userVocabularyRepository) ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := r.db.WithContext(ctx).
		Joins("Item").
		Where("user_vocabulary.user_id = ?", userID).
		Order("user_vocabulary.created_at DESC").
		Order("user_vocabulary.item_id ASC").
		Limit(limit).
		Offset(offset).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *userVocabularyRepository) Get(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error) {
	if _, err := parseID(itemID, "itemId"); err != nil {
		return nil, err
	}
	var m models.UserVocabulary
	if err := r.db.WithContext(ctx).First(&m, "user_id = ? AND item_id = ?", userID, itemID).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// CountByUser counts the caller's saved words; the write paths use it for the
// per-user word cap.
func (r *userVocabularyRepository) CountByUser(ctx context.Context, userID string) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).
		Model(&models.UserVocabulary{}).
		Where("user_id = ?", userID).
		Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// ListDueReviewState serves the due queue's review/learning/relearning rows,
// soonest first — the cards whose intervals the FSRS loop owns.
func (r *userVocabularyRepository) ListDueReviewState(ctx context.Context, userID string, limit int) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := r.db.WithContext(ctx).
		Joins("Item").
		Where("user_vocabulary.user_id = ? AND user_vocabulary.srs_due_at <= now() AND user_vocabulary.state <> ?",
			userID, enums.CardStateNew).
		Order("user_vocabulary.srs_due_at ASC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListDueNew serves the due queue's never-reviewed rows, soonest first; the
// service takes only as many as the day's new-card budget allows.
func (r *userVocabularyRepository) ListDueNew(ctx context.Context, userID string, limit int) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := r.db.WithContext(ctx).
		Joins("Item").
		Where("user_vocabulary.user_id = ? AND user_vocabulary.srs_due_at <= now() AND user_vocabulary.state = ?",
			userID, enums.CardStateNew).
		Order("user_vocabulary.srs_due_at ASC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// CountDueByLifecycle splits the due set into the three lifecycle buckets,
// each bounded by dueBefore (the study-day end): the learning bucket counts
// steps landing later today, exactly as Anki's remaining trio shows them.
func (r *userVocabularyRepository) CountDueByLifecycle(ctx context.Context, userID string, dueBefore time.Time) (int64, int64, int64, error) {
	var newCount, learningCount, reviewCount int64
	err := r.db.WithContext(ctx).
		Model(&models.UserVocabulary{}).
		Select(
			"COUNT(*) FILTER (WHERE state = ?) AS new_count, "+
				"COUNT(*) FILTER (WHERE state IN (?, ?)) AS learning_count, "+
				"COUNT(*) FILTER (WHERE state = ?) AS review_count",
			enums.CardStateNew, enums.CardStateLearning, enums.CardStateRelearning, enums.CardStateReview,
		).
		Where("user_id = ? AND srs_due_at <= ?", userID, dueBefore).
		Row().Scan(&newCount, &learningCount, &reviewCount)
	if err != nil {
		return 0, 0, 0, err
	}
	return newCount, learningCount, reviewCount, nil
}

// ApplyReview persists one grade atomically: the card row's new FSRS state
// and the review log row. Omit(clause.Associations) keeps the read-only Item
// relation out of the write path — a row read with the item attached must
// never upsert the item again.
func (r *userVocabularyRepository) ApplyReview(ctx context.Context, u *models.UserVocabulary, log *models.VocabularyReviewLog) error {
	if _, err := parseID(u.ItemID, "itemId"); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit(clause.Associations).Save(u).Error; err != nil {
			return err
		}
		return tx.Create(log).Error
	})
}

// Upsert saves per-user state over a shared item, updating an existing row.
// The (user_id, item_id) PK makes re-saving idempotent; NOTE only fills a NULL
// note (COALESCE), never replaces the learner's own.
func (r *userVocabularyRepository) Upsert(ctx context.Context, u *models.UserVocabulary) error {
	if _, err := parseID(u.ItemID, "itemId"); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "item_id"}},
		// A re-save may fill a NULL note, but never replaces a learner's own
		// note (spec Task 4 / Review Focus 4). Scheduling fields flow through
		// EXCLUDED too: the service layer decides what a re-save preserves.
		DoUpdates: clause.Assignments(map[string]interface{}{
			"note":             gorm.Expr("COALESCE(user_vocabulary.note, EXCLUDED.note)"),
			"encountered_form": gorm.Expr("COALESCE(user_vocabulary.encountered_form, EXCLUDED.encountered_form)"),
			"state":            gorm.Expr("EXCLUDED.state"),
			"stability":        gorm.Expr("EXCLUDED.stability"),
			"difficulty":       gorm.Expr("EXCLUDED.difficulty"),
			"reps":             gorm.Expr("EXCLUDED.reps"),
			"lapses":           gorm.Expr("EXCLUDED.lapses"),
			"remaining_steps":  gorm.Expr("EXCLUDED.remaining_steps"),
			"srs_due_at":       gorm.Expr("EXCLUDED.srs_due_at"),
			"last_reviewed_at": gorm.Expr("EXCLUDED.last_reviewed_at"),
			"updated_at":       gorm.Expr("EXCLUDED.updated_at"),
		}),
	}).Create(u).Error
}

func (r *userVocabularyRepository) Delete(ctx context.Context, userID, itemID string) error {
	if _, err := parseID(itemID, "itemId"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.UserVocabulary{}, "user_id = ? AND item_id = ?", userID, itemID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// FillNoteIfNull fills a NULL note and never replaces an existing one.
func (r *userVocabularyRepository) FillNoteIfNull(ctx context.Context, userID, itemID string, note *string) error {
	if note == nil {
		return nil
	}
	if _, err := parseID(itemID, "itemId"); err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).Model(&models.UserVocabulary{}).
		Where("user_id = ? AND item_id = ? AND note IS NULL", userID, itemID).
		Update("note", note).Error; err != nil {
		return err
	}
	return nil
}

func (r *userVocabularyRepository) UpdateNote(ctx context.Context, userID, itemID string, note *string) error {
	if _, err := parseID(itemID, "itemId"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&models.UserVocabulary{}).
		Where("user_id = ? AND item_id = ?", userID, itemID).
		Update("note", note)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ListGradedSince lists the caller's words graded within [since, now],
// most recent grade first, with the item attached. The EXISTS join keeps
// it one query that returns models — no log-to-card gluing in services.
func (r *userVocabularyRepository) ListGradedSince(ctx context.Context, userID string, since time.Time, limit int) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := r.db.WithContext(ctx).
		Joins("Item").
		Where(
			"user_vocabulary.user_id = ? AND EXISTS ("+
				"SELECT 1 FROM vocabulary_review_logs l "+
				"WHERE l.user_id = user_vocabulary.user_id "+
				"AND l.item_id = user_vocabulary.item_id "+
				"AND l.reviewed_at >= ?)",
			userID, since,
		).
		Order("user_vocabulary.last_reviewed_at DESC").
		Limit(limit).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListByItemIDs loads an explicit set of the caller's rows with their
// dictionary content attached — the one query behind an explicit relearn
// selection.
func (r *userVocabularyRepository) ListByItemIDs(ctx context.Context, userID string, itemIDs []string) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := r.db.WithContext(ctx).
		Joins("Item").
		Where("user_vocabulary.user_id = ? AND user_vocabulary.item_id IN ?", userID, itemIDs).
		Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}
