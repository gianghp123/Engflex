package repositories

import (
	"context"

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
	Upsert(ctx context.Context, u *models.UserVocabulary) error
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
		// note (spec Task 4 / Review Focus 4).
		DoUpdates: clause.Assignments(map[string]interface{}{
			"source_type":      gorm.Expr("EXCLUDED.source_type"),
			"source_id":        gorm.Expr("EXCLUDED.source_id"),
			"note":             gorm.Expr("COALESCE(user_vocabulary.note, EXCLUDED.note)"),
			"encountered_form": gorm.Expr("COALESCE(user_vocabulary.encountered_form, EXCLUDED.encountered_form)"),
			"mastered":         gorm.Expr("EXCLUDED.mastered"),
			"srs_due_at":       gorm.Expr("EXCLUDED.srs_due_at"),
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
