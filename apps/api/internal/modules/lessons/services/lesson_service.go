package services

import (
	"context"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/utils"
)

// LessonService owns section-first browsing: sections with units attached,
// in path order. The hub renders the whole path, unpaginated.
type LessonService interface {
	ListSections(ctx context.Context, userID string, req requests.ListLessons, isAdmin bool) ([]*models.LessonSection, error)
	GetDetail(ctx context.Context, id, userID string, isAdmin bool) (*models.Lesson, error)
	GetDetailBySlug(ctx context.Context, slug, userID string, isAdmin bool) (*models.Lesson, error)
	Create(ctx context.Context, req requests.CreateLesson) (*models.Lesson, error)
	Update(ctx context.Context, id string, req requests.UpdateLesson) (*models.Lesson, error)
	Delete(ctx context.Context, id string) error
	ListAllSections(ctx context.Context) ([]*models.LessonSection, error)
	CreateSection(ctx context.Context, req requests.CreateLessonSection) (*models.LessonSection, error)
	UpdateSection(ctx context.Context, id string, req requests.UpdateLessonSection) (*models.LessonSection, error)
	DeleteSection(ctx context.Context, id string) error
}

type lessonService struct {
	sections   repositories.LessonSectionRepository
	lessons    repositories.LessonRepository
	attempts   repositories.AttemptRepository
	activities repositories.LessonActivityRepository
	bookmarks  repositories.BookmarkRepository
	comments   repositories.CommentRepository
}

// NewLessonService builds the service over its repositories. None may be nil.
func NewLessonService(
	sections repositories.LessonSectionRepository,
	lessons repositories.LessonRepository,
	attempts repositories.AttemptRepository,
	activities repositories.LessonActivityRepository,
	bookmarks repositories.BookmarkRepository,
	comments repositories.CommentRepository,
) LessonService {
	return &lessonService{
		sections: sections, lessons: lessons, attempts: attempts, activities: activities,
		bookmarks: bookmarks, comments: comments,
	}
}

// usage computes the admin delete-impact block for one lesson: everything
// that would cascade or be orphaned if this row went away.
func (s *lessonService) usage(ctx context.Context, id string) []common.UsageItem {
	activities, _ := s.activities.CountByLesson(ctx, id)
	bookmarks, _ := s.bookmarks.CountByTarget(ctx, repositories.BookmarkTarget{LessonID: &id})
	comments, _ := s.comments.CountByTarget(ctx, repositories.CommentTarget{LessonID: &id})
	return []common.UsageItem{
		{Label: "activities", Count: activities},
		{Label: "bookmarks", Count: bookmarks},
		{Label: "comments", Count: comments},
	}
}

func (s *lessonService) ListSections(ctx context.Context, userID string, req requests.ListLessons, isAdmin bool) ([]*models.LessonSection, error) {
	publishStatus := req.PublishStatus
	if !isAdmin {
		publishStatus = ""
	}
	f := repositories.LessonUnitFilter{
		Level:         req.Level,
		Search:        strings.TrimSpace(req.Search),
		Skill:         req.Skill,
		PublishStatus: publishStatus,
	}
	secs, err := s.sections.ListWithUnits(ctx, f, isAdmin)
	if err != nil {
		appErr := common.FromDBError(err, "lesson section")
		logger.Report(ctx, "list lesson sections failed", appErr)
		return nil, appErr
	}
	if req.Status != "" {
		secs, err = s.filterByStatus(ctx, secs, userID, req.Status, isAdmin)
		if err != nil {
			return nil, err
		}
	}
	units, refs, err := s.attachActivitySummary(ctx, secs)
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "lesson sections listed", "count", len(secs), "units", units, "refs", refs)
	return secs, nil
}

// attachActivitySummary fills PartsTotal and refs-only Activities on the
// units that survived filters, with one refs query for the whole page —
// never a query per card. Refs arrive ordered by lesson then part; grouping
// preserves that order within each unit. Units with no activities keep an
// empty (non-nil) slice and a zero count so the hub renders without a
// detail fetch either way. It returns the attached unit and ref counts for
// the caller to log.
func (s *lessonService) attachActivitySummary(ctx context.Context, secs []*models.LessonSection) (units, refs int, err error) {
	n := 0
	for _, sec := range secs {
		n += len(sec.Units)
	}
	unitIDs := make([]string, 0, n)
	for _, sec := range secs {
		for _, unit := range sec.Units {
			unitIDs = append(unitIDs, unit.ID)
		}
	}
	if len(unitIDs) == 0 {
		return 0, 0, nil
	}
	refRows, err := s.activities.ListRefsByLessonIDs(ctx, unitIDs)
	if err != nil {
		appErr := common.FromDBError(err, "lesson activity")
		logger.Report(ctx, "list lesson activity refs failed", appErr)
		return 0, 0, appErr
	}
	byLesson := make(map[string][]*models.LessonActivity, len(unitIDs))
	for _, ref := range refRows {
		byLesson[ref.LessonID] = append(byLesson[ref.LessonID], ref)
	}
	for _, sec := range secs {
		for _, unit := range sec.Units {
			unitRefs := byLesson[unit.ID]
			if unitRefs == nil {
				unitRefs = []*models.LessonActivity{}
			}
			unit.Activities = unitRefs
			unit.PartsTotal = len(unitRefs)
		}
	}
	return len(unitIDs), len(refRows), nil
}

// filterByStatus keeps only units whose derived completion status (from the
// caller's own attempts) matches the requested one. Unstarted means "no
// attempt row at all" — never stored as a column (see enums.LessonStatus).
// Sections left empty by the filter are dropped for learners, same rule as
// the published-only/level filters above.
func (s *lessonService) filterByStatus(ctx context.Context, secs []*models.LessonSection, userID string, status enums.LessonStatus, isAdmin bool) ([]*models.LessonSection, error) {
	rows, err := s.attempts.ListLessonAttempts(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "list lesson attempts for status filter failed", appErr, "userID", userID)
		return nil, appErr
	}
	best := representativeLessonAttempts(rows)
	out := make([]*models.LessonSection, 0, len(secs))
	for _, sec := range secs {
		units := sec.Units[:0]
		for _, unit := range sec.Units {
			unitStatus := enums.LessonStatusUnstarted
			if a, ok := best[unit.ID]; ok {
				if a.Status == enums.AttemptStatusCompleted {
					unitStatus = enums.LessonStatusCompleted
				} else {
					unitStatus = enums.LessonStatusInProgress
				}
			}
			if unitStatus == status {
				units = append(units, unit)
			}
		}
		sec.Units = units
		if len(sec.Units) == 0 && !isAdmin {
			continue
		}
		out = append(out, sec)
	}
	return out, nil
}

// GetDetail: a draft unit is invisible to non-admins (404, existence not
// disclosed), same rule as every other admin-curated resource.
func (s *lessonService) GetDetail(ctx context.Context, id, userID string, isAdmin bool) (*models.Lesson, error) {
	m, err := s.lessons.GetDetail(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "get lesson detail failed", appErr, "id", id)
		return nil, appErr
	}
	if m.Status != enums.PublishStatusPublished && !isAdmin {
		return nil, common.NotFound("lesson not found")
	}
	if isAdmin {
		m.Usage = s.usage(ctx, id)
	}
	slog.InfoContext(ctx, "lesson detail found", "id", m.ID)
	return m, nil
}

func (s *lessonService) GetDetailBySlug(ctx context.Context, slug, userID string, isAdmin bool) (*models.Lesson, error) {
	m, err := s.lessons.GetDetailBySlug(ctx, slug)
	if err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "get lesson detail by slug failed", appErr, "slug", slug)
		return nil, appErr
	}
	if m.Status != enums.PublishStatusPublished && !isAdmin {
		return nil, common.NotFound("lesson not found")
	}
	slog.InfoContext(ctx, "lesson detail found", "id", m.ID, "slug", m.Slug)
	return m, nil
}

// toLessonDetails hand-maps the wire input into the model's jsonb-backed
// detail struct. copier's DeepCopy does not reliably recurse into a nested
// field whose destination type implements sql.Scanner/driver.Valuer (as
// LessonDetails does) when that field sits inside a larger struct copy —
// verified empirically against the identical ScenarioDetail case, which
// silently zeroed instead of erroring. This one nested field always gets an
// explicit line-up instead of a blanket utils.Map.
func toLessonDetails(in requests.LessonDetailsInput) models.LessonDetails {
	return models.LessonDetails{
		EstimatedDurationMin: in.EstimatedDurationMin,
		AcousticTargetPct:    in.AcousticTargetPct,
		CoverImageURL:        in.CoverImageURL,
		Skill:                in.Skill,
	}
}

// Create adds an admin-curated unit, starting as draft until explicitly
// published.
func (s *lessonService) Create(ctx context.Context, req requests.CreateLesson) (*models.Lesson, error) {
	m := &models.Lesson{}
	if err := utils.Map(m, req); err != nil {
		logger.Report(ctx, "map create lesson failed", err)
		return nil, common.Internal()
	}
	m.Details = toLessonDetails(req.Details)
	m.Status = enums.PublishStatusDraft
	if err := s.lessons.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "create lesson failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson created", "id", m.ID)
	return m, nil
}

func (s *lessonService) Update(ctx context.Context, id string, req requests.UpdateLesson) (*models.Lesson, error) {
	m, err := s.lessons.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "get lesson for update failed", appErr, "id", id)
		return nil, appErr
	}
	if err := utils.Map(m, req); err != nil {
		logger.Report(ctx, "map update lesson failed", err, "id", id)
		return nil, common.Internal()
	}
	if req.Details != nil {
		m.Details = toLessonDetails(*req.Details)
	}
	if req.Status != nil {
		m.Status = *req.Status
	}
	if err := s.lessons.Update(ctx, m); err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "update lesson failed", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson updated", "id", id)
	return m, nil
}

// Delete archives the lesson (soft delete, B4) instead of destroying it, so
// its activities/bookmarks/comments survive. A lesson with any attempt stays
// blocked exactly like before — this check replaces the DB's ON DELETE
// RESTRICT on attempts.lesson_id, which a soft-delete UPDATE never trips.
func (s *lessonService) Delete(ctx context.Context, id string) error {
	attempts, err := s.attempts.CountByLesson(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson")
		logger.Report(ctx, "failed to check lesson attempts before delete", appErr, "id", id)
		return appErr
	}
	if attempts > 0 {
		return common.Conflict("lesson is in use and cannot be deleted")
	}
	if err := s.lessons.Delete(ctx, id); err != nil {
		appErr := common.FromDeleteDBError(err, "lesson")
		logger.Report(ctx, "delete lesson failed", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "lesson deleted", "id", id)
	return nil
}

// ListAllSections returns every section unfiltered, position-ordered — the
// admin console's section picker and section-management table (unlike
// ListSections/ListWithUnits, which only ever return sections that have at
// least one matching unit for learners).
func (s *lessonService) ListAllSections(ctx context.Context) ([]*models.LessonSection, error) {
	secs, err := s.sections.List(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "lesson section")
		logger.Report(ctx, "list all lesson sections failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "all lesson sections listed", "count", len(secs))
	return secs, nil
}

func (s *lessonService) CreateSection(ctx context.Context, req requests.CreateLessonSection) (*models.LessonSection, error) {
	t := &models.LessonSection{}
	if err := utils.Map(t, req); err != nil {
		logger.Report(ctx, "map create lesson section failed", err)
		return nil, common.Internal()
	}
	if err := s.sections.Create(ctx, t); err != nil {
		appErr := common.FromDBError(err, "lesson section")
		logger.Report(ctx, "create lesson section failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson section created", "id", t.ID)
	return t, nil
}

func (s *lessonService) UpdateSection(ctx context.Context, id string, req requests.UpdateLessonSection) (*models.LessonSection, error) {
	t, err := s.sections.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "lesson section")
		logger.Report(ctx, "get lesson section for update failed", appErr, "id", id)
		return nil, appErr
	}
	if err := utils.Map(t, req); err != nil {
		logger.Report(ctx, "map update lesson section failed", err, "id", id)
		return nil, common.Internal()
	}
	if err := s.sections.Update(ctx, t); err != nil {
		appErr := common.FromDBError(err, "lesson section")
		logger.Report(ctx, "update lesson section failed", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "lesson section updated", "id", id)
	return t, nil
}

func (s *lessonService) DeleteSection(ctx context.Context, id string) error {
	if err := s.sections.Delete(ctx, id); err != nil {
		appErr := common.FromDeleteDBError(err, "lesson section")
		logger.Report(ctx, "delete lesson section failed", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "lesson section deleted", "id", id)
	return nil
}
