package repositories

import (
	"context"

	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// ScenarioFilter is the scenario list predicate. OnlyPublished forces the
// learner scope; otherwise Status (admin only) narrows to one publish state.
type ScenarioFilter struct {
	TopicID       *string
	Search        string
	CEFR          enums.ScenarioDifficulty
	Status        enums.PublishStatus
	OnlyPublished bool
	Limit         int
	Offset        int
}

// ScenarioRepository is the DB access layer for the scenarios table.
// Topics live in ScenarioTopicRepository.
//
// GetDetail reads two more tables (Topic, Persona) in one query. It lives here
// because it returns a scenario; the file is named for what comes back, not for
// every table the SQL happens to touch.
//
// List/Count take the filter so a draft scenario never leaks into a
// non-admin page. GetByID/GetDetail stay unfiltered: the service decides
// visibility for a single fetch, and conversations/services calls GetByID
// directly on this repository (bypassing ScenarioService) to resolve a
// conversation's scenario — that path must keep working unfiltered.
type ScenarioRepository interface {
	List(ctx context.Context, f ScenarioFilter) ([]*models.Scenario, error)
	Count(ctx context.Context, f ScenarioFilter) (int64, error)
	// ListPublishedLevels returns the distinct CEFR values of published
	// scenarios, ordered A1..C1. Marketing renders the real range.
	ListPublishedLevels(ctx context.Context) ([]enums.ScenarioDifficulty, error)
	GetByID(ctx context.Context, id string) (*models.Scenario, error)
	GetDetail(ctx context.Context, id string) (*models.Scenario, error)
	// GetDetailBySlug returns the scenario with its topic and persona joined,
	// keyed on the unique slug instead of the uuid.
	GetDetailBySlug(ctx context.Context, slug string) (*models.Scenario, error)
	Create(ctx context.Context, s *models.Scenario) error
	Update(ctx context.Context, s *models.Scenario) error
	Delete(ctx context.Context, id string) error
	// CountByPersona is the admin delete-impact count: scenarios that would
	// be orphaned (persona_id set to null) if this persona were deleted.
	CountByPersona(ctx context.Context, personaID string) (int64, error)
	WithTx(tx *gorm.DB) ScenarioRepository
}

type scenarioRepository struct {
	db *gorm.DB
}

// NewScenarioRepository builds the repository over the shared DB handle.
func NewScenarioRepository(db *gorm.DB) ScenarioRepository {
	return &scenarioRepository{db: db}
}

// WithTx returns the repository bound to the given transaction handle.
func (r *scenarioRepository) WithTx(tx *gorm.DB) ScenarioRepository {
	return &scenarioRepository{db: tx}
}

func applyScenarioFilters(q *gorm.DB, f ScenarioFilter) *gorm.DB {
	if f.TopicID != nil && *f.TopicID != "" {
		q = q.Where("scenarios.topic_id = ?", *f.TopicID)
	}
	if f.Search != "" {
		// Table-qualified: the Persona join below brings personas.objective
		// into scope, and a bare `objective` would read ambiguous.
		like := "%" + f.Search + "%"
		q = q.Where("scenarios.title ILIKE ? OR scenarios.objective ILIKE ?", like, like)
	}
	if f.CEFR != "" {
		q = q.Where("scenarios.cefr_level = ?", f.CEFR)
	}
	if f.OnlyPublished {
		q = q.Where("scenarios.status = ?", enums.PublishStatusPublished)
	} else if f.Status != "" {
		q = q.Where("scenarios.status = ?", f.Status)
	}
	return q
}

func (r *scenarioRepository) List(ctx context.Context, f ScenarioFilter) ([]*models.Scenario, error) {
	var out []*models.Scenario
	// Both joins are belongs-to (one row per scenario), so Limit/Offset on
	// the base table stay exact. Count stays join-free below.
	q := applyScenarioFilters(r.db.WithContext(ctx).Model(&models.Scenario{}).
		Joins("Topic").
		Joins("Persona"), f)
	if err := q.Order("scenarios.created_at DESC").Order("scenarios.id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (r *scenarioRepository) Count(ctx context.Context, f ScenarioFilter) (int64, error) {
	var n int64
	q := applyScenarioFilters(r.db.WithContext(ctx).Model(&models.Scenario{}), f)
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

func (r *scenarioRepository) CountByPersona(ctx context.Context, personaID string) (int64, error) {
	if _, err := parseID(personaID, "personaId"); err != nil {
		return 0, err
	}
	var n int64
	err := r.db.WithContext(ctx).Model(&models.Scenario{}).Where("persona_id = ?", personaID).Count(&n).Error
	return n, err
}

func (r *scenarioRepository) ListPublishedLevels(ctx context.Context) ([]enums.ScenarioDifficulty, error) {
	var raw []string
	if err := r.db.WithContext(ctx).
		Model(&models.Scenario{}).
		Where("status = ?", enums.PublishStatusPublished).
		Distinct("cefr_level").
		Order("cefr_level ASC").
		Pluck("cefr_level", &raw).Error; err != nil {
		return nil, err
	}
	out := make([]enums.ScenarioDifficulty, 0, len(raw))
	for _, level := range raw {
		out = append(out, enums.ScenarioDifficulty(level))
	}
	return out, nil
}

func (r *scenarioRepository) GetByID(ctx context.Context, id string) (*models.Scenario, error) {
	if _, err := parseID(id, "scenarioId"); err != nil {
		return nil, err
	}
	var m models.Scenario
	if err := r.db.WithContext(ctx).First(&m, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

// GetDetail returns the scenario with its topic and partner persona in a
// single query. Joins (not Preload) issues one round trip: Preload fans out
// to a query per association, which is exactly the N+1 this replaces. Both
// joins are LEFT, so a scenario without a persona comes back with nil
// Persona instead of vanishing.
func (r *scenarioRepository) GetDetail(ctx context.Context, id string) (*models.Scenario, error) {
	if _, err := parseID(id, "scenarioId"); err != nil {
		return nil, err
	}
	var m models.Scenario
	if err := r.db.WithContext(ctx).
		Joins("Topic").
		Joins("Persona").
		Where("scenarios.id = ?", id).
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *scenarioRepository) GetDetailBySlug(ctx context.Context, slug string) (*models.Scenario, error) {
	var m models.Scenario
	if err := r.db.WithContext(ctx).
		Joins("Topic").
		Joins("Persona").
		Where("scenarios.slug = ?", slug).
		First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *scenarioRepository) Create(ctx context.Context, s *models.Scenario) error {
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *scenarioRepository) Update(ctx context.Context, s *models.Scenario) error {
	result := r.db.WithContext(ctx).Save(s)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *scenarioRepository) Delete(ctx context.Context, id string) error {
	if _, err := parseID(id, "scenarioId"); err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Delete(&models.Scenario{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
