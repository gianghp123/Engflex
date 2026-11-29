package services

import (
	"context"
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/videos/dtos/requests"
	"engflex-api/internal/utils"
	"log/slog"
	"strings"
)

type VideoExerciseService interface {
	List(ctx context.Context, req requests.ListVideoExercises, limit int, offset int, isAdmin bool) ([]*models.VideoExercise, int64, error)
	GetByID(ctx context.Context, id, userID string, isAdmin bool) (*models.VideoExercise, error)
	GetBySlug(ctx context.Context, slug, userID string, isAdmin bool) (*models.VideoExercise, error)
	Create(ctx context.Context, req requests.CreateVideoExercise) (*models.VideoExercise, error)
	Update(ctx context.Context, id string, req requests.UpdateVideoExercise) (*models.VideoExercise, error)
	Delete(ctx context.Context, id string) error
}

type videoExerciseService struct {
	repo    repositories.VideoExerciseRepository
	premium common.PremiumChecker
}

// reservedVideoSlug would be shadowed on the web by
// /videos/categories/$categorySlug, so the service refuses it instead of
// creating an unreachable detail page.
const reservedVideoSlug = "categories"

func NewVideoExerciseService(repo repositories.VideoExerciseRepository, premium common.PremiumChecker) VideoExerciseService {
	return &videoExerciseService{repo: repo, premium: premium}
}

func (s *videoExerciseService) List(ctx context.Context, req requests.ListVideoExercises, limit, offset int, isAdmin bool) ([]*models.VideoExercise, int64, error) {
	f := repositories.VideoExerciseFilter{
		Search:        req.Search,
		OnlyPublished: !isAdmin,
		Limit:         limit,
		Offset:        offset,
	}
	if req.CategoryID != nil {
		f.CategoryID = *req.CategoryID
	}
	if req.CEFRLevel != nil {
		f.CEFRLevel = string(*req.CEFRLevel)
	}
	lessons, err := s.repo.List(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to list video exercises", appErr)
		return nil, 0, appErr
	}
	total, err := s.repo.Count(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to count video exercises", appErr)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "video exercises listed", "count", len(lessons), "total", total)
	return lessons, total, nil
}

// GetByID: a draft exercise is invisible to non-admins (404, existence not
// disclosed), same rule as vocabulary items/decks.
func (s *videoExerciseService) GetByID(ctx context.Context, id, userID string, isAdmin bool) (*models.VideoExercise, error) {
	lesson, err := s.repo.GetDetail(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to get video exercise", appErr, "id", id)
		return nil, appErr
	}
	if lesson.Status != enums.PublishStatusPublished && !isAdmin {
		return nil, common.NotFound("video exercise not found")
	}
	if err := common.RequirePremiumAccess(ctx, s.premium, userID, isAdmin, lesson.IsPremium); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "video exercise found", "video_exercise_id", lesson.ID)
	return lesson, nil
}

// GetBySlug mirrors GetByID for the slug-keyed route: a draft exercise is
// invisible to non-admins (404), a published premium exercise stays visible
// as an upsell but 403s unless the caller is admin or premium.
func (s *videoExerciseService) GetBySlug(ctx context.Context, slug, userID string, isAdmin bool) (*models.VideoExercise, error) {
	m, err := s.repo.GetDetailBySlug(ctx, slug)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to get video exercise by slug", appErr, "slug", slug)
		return nil, appErr
	}
	if m.Status != enums.PublishStatusPublished && !isAdmin {
		return nil, common.NotFound("video exercise not found")
	}
	if err := common.RequirePremiumAccess(ctx, s.premium, userID, isAdmin, m.IsPremium); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "video exercise found by slug", "video_exercise_id", m.ID, "slug", slug)
	return m, nil
}

// Create is admin-only (route-gated) and always starts as draft — only an
// explicit publish makes it visible to learners.
func (s *videoExerciseService) Create(ctx context.Context, req requests.CreateVideoExercise) (*models.VideoExercise, error) {
	lesson := &models.VideoExercise{}
	if err := utils.Map(lesson, req); err != nil {
		logger.Report(ctx, "map create video exercise failed", err)
		return nil, common.Internal()
	}
	lesson.Slug = strings.TrimSpace(lesson.Slug)
	if lesson.Slug == "" {
		lesson.Slug = utils.NewSuffixedSlug(lesson.Title)
	}
	if lesson.Slug == reservedVideoSlug {
		return nil, common.BadRequest(`slug "categories" is reserved by the video category route`)
	}
	lesson.Status = enums.PublishStatusDraft
	err := s.repo.Create(ctx, lesson)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to create video exercise", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "video exercise created", "video_exercise_id", lesson.ID)
	return lesson, nil
}

func (s *videoExerciseService) Update(ctx context.Context, id string, req requests.UpdateVideoExercise) (*models.VideoExercise, error) {
	lesson, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to get video exercise for update", appErr, "id", id)
		return nil, appErr
	}
	oldSlug := lesson.Slug
	if err := utils.Map(lesson, req); err != nil {
		logger.Report(ctx, "map update video exercise failed", err, "id", id)
		return nil, common.Internal()
	}
	lesson.Slug = strings.TrimSpace(lesson.Slug)
	if lesson.Slug == "" {
		lesson.Slug = oldSlug
	}
	if lesson.Slug == reservedVideoSlug {
		return nil, common.BadRequest(`slug "categories" is reserved by the video category route`)
	}
	if req.Status != nil {
		lesson.Status = *req.Status
	}
	if req.IsPremium != nil {
		lesson.IsPremium = *req.IsPremium
	}
	if err := s.repo.Update(ctx, lesson); err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to update video exercise", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "video exercise updated", "video_exercise_id", lesson.ID)
	return lesson, nil
}

func (s *videoExerciseService) Delete(ctx context.Context, id string) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		appErr := common.FromDBError(err, "video exercise")
		logger.Report(ctx, "failed to delete video exercise", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "video exercise deleted", "id", id)
	return nil
}
