package repositories

import (
	"context"
	"strings"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/utils"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VocabularyItemFilter is the dictionary list predicate. OnlyPublished forces
// the published scope for learners; otherwise Status (admin only) narrows to
// one publish state. Search matches term, English definition, or Vietnamese definition.
type VocabularyItemFilter struct {
	Search        string
	CEFR          enums.CEFR
	Status        enums.PublishStatus
	OnlyPublished bool
	Limit         int
	Offset        int
}

// VocabularyItemRepository is the DB access layer for the vocabulary_items table.
//
// The read surface arrives with the module that needs it. List/Count take the
// filter so draft entries never leak into a non-admin page (the filter must
// happen before LIMIT/OFFSET, not after — otherwise pages and counts drift);
// ListByTermKeyPrefix is the bounded candidate pool for fuzzy fills. GetByID
// stays unfiltered; the service decides visibility for a single fetch the
// same way it does for decks.
type VocabularyItemRepository interface {
	List(ctx context.Context, f VocabularyItemFilter) ([]*models.VocabularyItem, error)
	Count(ctx context.Context, f VocabularyItemFilter) (int64, error)
	ListByTermKeyPrefix(ctx context.Context, prefix string, limit int) ([]*models.VocabularyItem, error)
	GetByID(ctx context.Context, id string) (*models.VocabularyItem, error)
	GetVisibleByTermKey(ctx context.Context, userID, termKey string) (*models.VocabularyItem, error)
	Create(ctx context.Context, i *models.VocabularyItem) error
	Update(ctx context.Context, i *models.VocabularyItem) error
	SetAudioUS(ctx context.Context, id, key string) error
	Delete(ctx context.Context, id string) error
	WithTx(tx *gorm.DB) VocabularyItemRepository
}

type vocabularyItemRepository struct {
	db *gorm.DB
}

// NewVocabularyItemRepository builds the repository over the shared DB handle.
func NewVocabularyItemRepository(db *gorm.DB) VocabularyItemRepository {
	return &vocabularyItemRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *vocabularyItemRepository) WithTx(tx *gorm.DB) VocabularyItemRepository {
	return &vocabularyItemRepository{db: tx}
}

// escapeLike makes user text literal inside LIKE/ILIKE patterns.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func applyVocabularyItemFilters(q *gorm.DB, f VocabularyItemFilter) *gorm.DB {
	if f.OnlyPublished {
		q = q.Where("status = ?", enums.PublishStatusPublished)
	} else if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.CEFR != "" {
		q = q.Where("cefr = ?", f.CEFR)
	}
	if f.Search != "" {
		like := "%" + escapeLike(f.Search) + "%"
		q = q.Where(`term ILIKE ? ESCAPE '\' OR definition ILIKE ? ESCAPE '\' OR definition_vi ILIKE ? ESCAPE '\'`, like, like, like)
	}
	return q
}

func (r *vocabularyItemRepository) List(ctx context.Context, f VocabularyItemFilter) ([]*models.VocabularyItem, error) {
	var out []*models.VocabularyItem
	q := applyVocabularyItemFilters(r.db.WithContext(ctx).Model(&models.VocabularyItem{}), f)
	if f.Search != "" {
		// Rank the page like the dictionary panel expects: exact term key,
		// then prefix, then substring; shorter terms first inside a tier, with
		// created_at/id as the final stable tiebreak. Fuzzy fills happen in the
		// service, not here.
		key := utils.TermKey(f.Search)
		q = q.Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:                `CASE WHEN term_key = ? THEN 0 WHEN term_key LIKE ? ESCAPE '\' THEN 1 ELSE 2 END, length(term_key), term_key, created_at DESC, id DESC`,
			Vars:               []interface{}{key, escapeLike(key) + "%"},
			WithoutParentheses: true,
		}})
	} else {
		q = q.Order("created_at DESC").Order("id DESC")
	}
	if err := q.Limit(f.Limit).Offset(f.Offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// ListByTermKeyPrefix returns published curated headwords sharing a normalized
// key prefix, shortest first. The service uses it as the candidate pool for
// fuzzy suggestions; callers pass the prefix without a wildcard.
func (r *vocabularyItemRepository) ListByTermKeyPrefix(ctx context.Context, prefix string, limit int) ([]*models.VocabularyItem, error) {
	var rows []*models.VocabularyItem
	err := r.db.WithContext(ctx).
		Model(&models.VocabularyItem{}).
		Where(`term_key LIKE ? ESCAPE '\'`, escapeLike(prefix)+"%").
		Where("created_by_user_id IS NULL AND status = ?", enums.PublishStatusPublished).
		Order("length(term_key)").Order("term_key").
		Limit(limit).Find(&rows).Error
	return rows, err
}

func (r *vocabularyItemRepository) Count(ctx context.Context, f VocabularyItemFilter) (int64, error) {
	var n int64
	q := applyVocabularyItemFilters(r.db.WithContext(ctx).Model(&models.VocabularyItem{}), f)
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *vocabularyItemRepository) GetByID(ctx context.Context, id string) (*models.VocabularyItem, error) {
	if _, err := parseID(id, "id"); err != nil {
		return nil, err
	}
	var m models.VocabularyItem
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// GetVisibleByTermKey finds one dictionary entry by its normalized key: the
// caller's own entry wins, else the published curated one. A draft curated
// entry is invisible. One query; the two partial unique indexes cover both
// branches. The caller normalizes with utils.TermKey — the repository does
// not own that rule.
func (r *vocabularyItemRepository) GetVisibleByTermKey(ctx context.Context, userID, termKey string) (*models.VocabularyItem, error) {
	var m models.VocabularyItem
	if err := r.db.WithContext(ctx).
		Where("term_key = ?", termKey).
		Where("(created_by_user_id = ? OR (created_by_user_id IS NULL AND status = ?))",
			userID, enums.PublishStatusPublished).
		Order("(created_by_user_id IS NOT NULL) DESC").
		Limit(1).
		Take(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *vocabularyItemRepository) Create(ctx context.Context, i *models.VocabularyItem) error {
	return r.db.WithContext(ctx).Create(i).Error
}

func (r *vocabularyItemRepository) Update(ctx context.Context, i *models.VocabularyItem) error {
	result := r.db.WithContext(ctx).Save(i)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// SetAudioUS records the generated/clip object key without touching the rest
// of details, so concurrent edits to the article cannot be lost.
func (r *vocabularyItemRepository) SetAudioUS(ctx context.Context, id, key string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).
		Model(&models.VocabularyItem{}).
		Where("id = ?", id).
		Update("details", gorm.Expr("details || jsonb_build_object('audioUs', ?::text)", key))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *vocabularyItemRepository) Delete(ctx context.Context, id string) error {
	if _, err := parseID(id, "id"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.VocabularyItem{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
