package services

import (
	"context"
	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/videos/dtos/requests"
	"engflex-api/internal/utils"
	"log/slog"
)

type VideoCategoryService interface {
	List(ctx context.Context, limit, offset int) ([]*models.VideoCategory, int64, error)
	ListWithPreview(ctx context.Context, f repositories.VideoCategoryPreviewFilter) ([]*models.VideoCategoryCatalog, error)
	GetByID(ctx context.Context, id string, isAdmin bool) (*models.VideoCategory, error)
	Create(ctx context.Context, req requests.CreateVideoCategory) (*models.VideoCategory, error)
	Update(ctx context.Context, id string, req requests.UpdateVideoCategory) (*models.VideoCategory, error)
	Delete(ctx context.Context, id string) error
	Count(ctx context.Context) (int64, error)
}

type videoCategoryService struct {
	repo      repositories.VideoCategoryRepository
	exercises repositories.VideoExerciseRepository
}

func NewVideoCategoryService(repo repositories.VideoCategoryRepository, exercises repositories.VideoExerciseRepository) VideoCategoryService {
	return &videoCategoryService{repo: repo, exercises: exercises}
}

// usage computes the admin delete-impact block for one video category.
func (s *videoCategoryService) usage(ctx context.Context, id string) []common.UsageItem {
	exercises, _ := s.exercises.Count(ctx, repositories.VideoExerciseFilter{CategoryID: id})
	return []common.UsageItem{
		{Label: "exercises", Count: exercises},
	}
}

func (s *videoCategoryService) Create(ctx context.Context, req requests.CreateVideoCategory) (*models.VideoCategory, error) {
	category := &models.VideoCategory{}
	if err := utils.Map(category, req); err != nil {
		logger.Report(ctx, "map create video category failed", err, "name", req.Name)
		return nil, common.Internal()
	}
	err := s.repo.Create(ctx, category)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to create video category", appErr, "name", req.Name)
		return nil, appErr
	}
	slog.InfoContext(ctx, "video category created", "video_category_id", category.ID)
	return category, nil
}

func (s *videoCategoryService) Update(ctx context.Context, id string, req requests.UpdateVideoCategory) (*models.VideoCategory, error) {
	category, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to find video category for update", appErr, "id", id)
		return nil, appErr
	}
	if err := utils.Map(category, req); err != nil {
		logger.Report(ctx, "map update video category failed", err, "id", id)
		return nil, common.Internal()
	}
	if err := s.repo.Update(ctx, category); err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to update video category", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "video category updated", "video_category_id", category.ID)
	return category, nil
}

func (s *videoCategoryService) Delete(ctx context.Context, id string) error {
	err := s.repo.Delete(ctx, id)

	if err != nil {
		appErr := common.FromDeleteDBError(err, "video category")
		logger.Report(ctx, "failed to delete video category", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "video category deleted", "id", id)
	return nil
}

func (s *videoCategoryService) GetByID(ctx context.Context, id string, isAdmin bool) (*models.VideoCategory, error) {
	category, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to get video category", appErr, "id", id)
		return nil, appErr
	}
	if isAdmin {
		category.Usage = s.usage(ctx, id)
	}
	slog.InfoContext(ctx, "video category found", "video_category_id", category.ID)
	return category, nil
}

func (s *videoCategoryService) Count(ctx context.Context) (int64, error) {
	count, err := s.repo.Count(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to count video category", appErr)
		return 0, appErr
	}
	slog.InfoContext(ctx, "video category count", "count", count)
	return count, nil
}

func (s *videoCategoryService) List(ctx context.Context, limit, offset int) ([]*models.VideoCategory, int64, error) {
	categories, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to list video categories", appErr)
		return nil, 0, appErr
	}
	total, err := s.repo.Count(ctx)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to count video categories", appErr)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "video categories listed", "count", len(categories), "total", total)
	return categories, total, nil
}

func (s *videoCategoryService) ListWithPreview(ctx context.Context, f repositories.VideoCategoryPreviewFilter) ([]*models.VideoCategoryCatalog, error) {
	if f.PreviewK < 1 {
		f.PreviewK = common.VideoPreviewDefault
	}
	if f.PreviewK > common.VideoPreviewMax {
		f.PreviewK = common.VideoPreviewMax
	}
	categories, err := s.repo.ListWithPreview(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "video category")
		logger.Report(ctx, "failed to list video categories with preview", appErr, "preview_k", f.PreviewK)
		return nil, appErr
	}
	slog.InfoContext(ctx, "video categories with preview listed", "count", len(categories), "preview_k", f.PreviewK)
	return categories, nil
}
