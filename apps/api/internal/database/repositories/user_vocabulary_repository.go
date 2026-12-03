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
// ListByUser joins Item in one round trip (Joins("Item")) — the caller
// renders a word's term/definition alongside the save state, so a second,
// independently-paginated catalog fetch plus a client-side map-by-id join is
// exactly the anti-pattern this join replaces (the vocabulary hub bug it
// fixed: a saved word whose catalog page got pushed past MaxPageSize by
// newer entries would silently vanish from "my vocabulary", because the
// client-side join could never find it).
type UserVocabularyRepository interface {
	ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, error)
	CountByUser(ctx context.Context, userID string) (int64, error)
	Get(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error)
	Upsert(ctx context.Context, u *models.UserVocabulary) error
	UpdateNote(ctx context.Context, userID, itemID string, note *string) error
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

// forUser scopes to one caller's rows — shared by every method below so the
// predicate cannot drift between them (the house pattern: see
// vocabulary_item_repository.go's visiblePublished, vocabulary_deck_repository.go's
// visibleToUser).
func forUser(db *gorm.DB, userID string) *gorm.DB {
	return db.Where("user_vocabulary.user_id = ?", userID)
}

func (r *userVocabularyRepository) ListByUser(ctx context.Context, userID string, limit, offset int) ([]*models.UserVocabulary, error) {
	var out []*models.UserVocabulary
	if err := forUser(r.db.WithContext(ctx).Joins("Item"), userID).
		Order("user_vocabulary.created_at DESC").
		Limit(limit).Offset(offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *userVocabularyRepository) CountByUser(ctx context.Context, userID string) (int64, error) {
	var n int64
	if err := forUser(r.db.WithContext(ctx).Model(&models.UserVocabulary{}), userID).Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// Get also joins Item — the Save response (which re-reads via Get right
// after Upsert) must carry the same shape GET /user-vocabulary does, or a
// caller that saves a word and reads `item` straight off the response sees
// it populated from List but nil from Save for an identical row.
func (r *userVocabularyRepository) Get(ctx context.Context, userID, itemID string) (*models.UserVocabulary, error) {
	if _, err := parseID(itemID, "itemId"); err != nil {
		return nil, err
	}
	var m models.UserVocabulary
	if err := forUser(r.db.WithContext(ctx).Joins("Item"), userID).
		First(&m, "user_vocabulary.item_id = ?", itemID).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// Upsert saves per-user state over a shared item, replacing any previous
// row. The (user_id, item_id) PK makes re-saving idempotent.
func (r *userVocabularyRepository) Upsert(ctx context.Context, u *models.UserVocabulary) error {
	if _, err := parseID(u.ItemID, "itemId"); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "item_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"source_type", "source_id", "note", "mastered", "srs_due_at", "updated_at"}),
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
