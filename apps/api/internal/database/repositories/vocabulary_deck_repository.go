package repositories

import (
	"context"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"

	"gorm.io/gorm"
)

// VocabularyDeckFilter is the deck-list predicate. IsDefault is the
// system-vs-personal scope: true = curated system decks, false = the caller's
// own decks, nil = both.
type VocabularyDeckFilter struct {
	Search     string
	CategoryID string
	Status     enums.PublishStatus
	IsDefault  *bool
	Limit      int
	Offset     int
}

// VocabularyDeckRepository is the DB access layer for the vocabulary_decks table.
// GetDetail joins the category in one round trip. Items page separately via
// VocabularyDeckItemRepository.ListByDeck (a deck with many cards must not
// cartesian-duplicate the parent into a join).
type VocabularyDeckRepository interface {
	ListByUser(ctx context.Context, userID string, isAdmin bool, f VocabularyDeckFilter) ([]*models.VocabularyDeck, error)
	CountByUser(ctx context.Context, userID string, isAdmin bool, f VocabularyDeckFilter) (int64, error)
	// CountByCategory is the admin delete-impact count: decks that would be
	// orphaned (category_id set to null) if this category were deleted.
	CountByCategory(ctx context.Context, categoryID string) (int64, error)
	GetByID(ctx context.Context, id string) (*models.VocabularyDeck, error)
	GetDetail(ctx context.Context, id string) (*models.VocabularyDeck, error)
	Create(ctx context.Context, d *models.VocabularyDeck) error
	Update(ctx context.Context, d *models.VocabularyDeck) error
	Delete(ctx context.Context, id string) error
	WithTx(tx *gorm.DB) VocabularyDeckRepository
}

type vocabularyDeckRepository struct {
	db *gorm.DB
}

// NewVocabularyDeckRepository builds the repository over the shared DB handle.
func NewVocabularyDeckRepository(db *gorm.DB) VocabularyDeckRepository {
	return &vocabularyDeckRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *vocabularyDeckRepository) WithTx(tx *gorm.DB) VocabularyDeckRepository {
	return &vocabularyDeckRepository{db: tx}
}

// visibleToUser scopes decks the caller may see: everything they own, plus
// published system decks (IsDefault) curated by admin for every learner. An
// admin additionally sees every system deck regardless of status — the admin
// console lists drafts other admins created, mirroring GetDetail's
// isAdmin bypass and canManageDeck (both let any admin reach any system
// deck once they have its id; list access must not be narrower than that).
func visibleToUser(db *gorm.DB, userID string, isAdmin bool) *gorm.DB {
	if isAdmin {
		return db.Where("user_id = ? OR is_default = true", userID)
	}
	return db.Where("user_id = ? OR (is_default = true AND status = ?)", userID, enums.PublishStatusPublished)
}

func applyVocabularyDeckFilters(q *gorm.DB, f VocabularyDeckFilter) *gorm.DB {
	if f.Search != "" {
		// Table-qualified: the Category join brings vocabulary_categories.name
		// and vocabulary_categories.description into scope, and bare column
		// names would read ambiguous.
		like := "%" + f.Search + "%"
		q = q.Where("vocabulary_decks.name ILIKE ? OR vocabulary_decks.description ILIKE ?", like, like)
	}
	if f.CategoryID != "" {
		q = q.Where("vocabulary_decks.category_id = ?", f.CategoryID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.IsDefault != nil {
		q = q.Where("is_default = ?", *f.IsDefault)
	}
	return q
}

func (r *vocabularyDeckRepository) ListByUser(ctx context.Context, userID string, isAdmin bool, f VocabularyDeckFilter) ([]*models.VocabularyDeck, error) {
	var out []*models.VocabularyDeck
	// Category rides a belongs-to join: one row per deck, so pages stay
	// exact. CountByUser stays join-free. The order key is table-qualified:
	// vocabulary_categories also carries created_at.
	q := applyVocabularyDeckFilters(visibleToUser(r.db.WithContext(ctx), userID, isAdmin).Joins("Category"), f)
	if err := q.Order("vocabulary_decks.created_at DESC").Order("vocabulary_decks.id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *vocabularyDeckRepository) CountByUser(ctx context.Context, userID string, isAdmin bool, f VocabularyDeckFilter) (int64, error) {
	var n int64
	q := applyVocabularyDeckFilters(visibleToUser(r.db.WithContext(ctx).Model(&models.VocabularyDeck{}), userID, isAdmin), f)
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *vocabularyDeckRepository) CountByCategory(ctx context.Context, categoryID string) (int64, error) {
	if _, err := parseID(categoryID, "categoryId"); err != nil {
		return 0, err
	}
	var n int64
	err := r.db.WithContext(ctx).Model(&models.VocabularyDeck{}).Where("category_id = ?", categoryID).Count(&n).Error
	return n, err
}

func (r *vocabularyDeckRepository) GetByID(ctx context.Context, id string) (*models.VocabularyDeck, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.VocabularyDeck
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *vocabularyDeckRepository) GetDetail(ctx context.Context, id string) (*models.VocabularyDeck, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.VocabularyDeck
	if err := r.db.WithContext(ctx).Joins("Category").First(&m, "vocabulary_decks.id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *vocabularyDeckRepository) Create(ctx context.Context, d *models.VocabularyDeck) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *vocabularyDeckRepository) Update(ctx context.Context, d *models.VocabularyDeck) error {
	result := r.db.WithContext(ctx).Save(d)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *vocabularyDeckRepository) Delete(ctx context.Context, id string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.VocabularyDeck{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
