package services

import (
	"context"
	"log/slog"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/bookmarks/dtos/requests"
	"engflex-api/internal/utils"
)

type BookmarkService interface {
	ListByUser(ctx context.Context, userID string, target *repositories.BookmarkTarget, kind string) ([]*models.Bookmark, error)
	Save(ctx context.Context, userID string, req requests.SaveBookmark, isAdmin bool) (*models.Bookmark, error)
	Unsave(ctx context.Context, userID string, target repositories.BookmarkTarget) error
	UpdateNote(ctx context.Context, userID string, target repositories.BookmarkTarget, note *string) error
	Library(ctx context.Context, userID, kind, search string, isAdmin bool, limit, offset int) (*models.SavedLibrary, int64, error)
}

type bookmarkService struct {
	repo    repositories.BookmarkRepository
	library repositories.SavedItemRepository
}

func NewBookmarkService(repo repositories.BookmarkRepository, library repositories.SavedItemRepository) BookmarkService {
	return &bookmarkService{repo: repo, library: library}
}

func (s *bookmarkService) ListByUser(ctx context.Context, userID string, target *repositories.BookmarkTarget, kind string) ([]*models.Bookmark, error) {
	items, err := s.repo.ListByUser(ctx, userID, target, kind)
	if err != nil {
		appErr := common.FromDBError(err, "bookmark")
		logger.Report(ctx, "list bookmarks failed", appErr, "userID", userID, "kind", kind)
		return nil, appErr
	}
	slog.InfoContext(ctx, "bookmarks listed", "count", len(items), "kind", kind)
	return items, nil
}

func (s *bookmarkService) Save(ctx context.Context, userID string, req requests.SaveBookmark, isAdmin bool) (*models.Bookmark, error) {
	target := repositories.BookmarkTarget{
		LessonID: req.LessonID, VideoExerciseID: req.VideoExerciseID, StoryID: req.StoryID,
	}
	if err := target.Validate(); err != nil {
		return nil, common.BadRequest("exactly one of lessonId, videoExerciseId, storyId is required")
	}
	if err := s.checkTarget(ctx, userID, target, isAdmin); err != nil {
		return nil, err
	}
	b := &models.Bookmark{UserID: userID}
	if err := utils.Map(b, req); err != nil {
		logger.Report(ctx, "map save bookmark failed", err)
		return nil, common.Internal()
	}
	if err := s.repo.Create(ctx, b); err != nil {
		appErr := common.FromDBError(err, "bookmark")
		logger.Report(ctx, "save bookmark failed", appErr, "userID", userID)
		return nil, appErr
	}
	got, err := s.repo.Get(ctx, userID, target)
	if err != nil {
		appErr := common.FromDBError(err, "bookmark")
		logger.Report(ctx, "read saved bookmark failed", appErr, "userID", userID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "bookmark saved", "userID", userID)
	return got, nil
}

func (s *bookmarkService) Unsave(ctx context.Context, userID string, target repositories.BookmarkTarget) error {
	if err := s.repo.Delete(ctx, userID, target); err != nil {
		appErr := common.FromDBError(err, "bookmark")
		logger.Report(ctx, "unsave bookmark failed", appErr, "userID", userID)
		return appErr
	}
	slog.InfoContext(ctx, "bookmark unsaved", "userID", userID)
	return nil
}

func (s *bookmarkService) UpdateNote(ctx context.Context, userID string, target repositories.BookmarkTarget, note *string) error {
	if err := s.repo.UpdateNote(ctx, userID, target, note); err != nil {
		appErr := common.FromDBError(err, "bookmark")
		logger.Report(ctx, "bookmark note update failed", appErr, "userID", userID)
		return appErr
	}
	slog.InfoContext(ctx, "bookmark note updated", "userID", userID)
	return nil
}

func (s *bookmarkService) Library(ctx context.Context, userID, kind, search string, isAdmin bool, limit, offset int) (*models.SavedLibrary, int64, error) {
	library, err := s.library.LibraryStats(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "saved library")
		logger.Report(ctx, "read saved library stats failed", appErr)
		return nil, 0, appErr
	}
	library.Items, err = s.library.ListLibrary(ctx, userID, kind, search, isAdmin, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "saved library")
		logger.Report(ctx, "list saved library failed", appErr)
		return nil, 0, appErr
	}
	total, err := s.library.CountLibrary(ctx, userID, kind, search, isAdmin)
	if err != nil {
		appErr := common.FromDBError(err, "saved library")
		logger.Report(ctx, "count saved library failed", appErr)
		return nil, 0, appErr
	}
	slog.InfoContext(ctx, "saved library listed", "count", len(library.Items))
	return library, total, nil
}

func (s *bookmarkService) checkTarget(ctx context.Context, userID string, target repositories.BookmarkTarget, isAdmin bool) error {
	item, err := s.library.GetTarget(ctx, target)
	if err != nil {
		appErr := common.FromDBError(err, "bookmark content")
		logger.Report(ctx, "bookmark target lookup failed", appErr)
		return appErr
	}
	switch {
	case item.Lesson != nil:
		if !isAdmin && item.Lesson.Status != enums.PublishStatusPublished {
			return common.NotFound("bookmark content not found")
		}
	case item.VideoExercise != nil:
		if !isAdmin && item.VideoExercise.Status != enums.PublishStatusPublished {
			return common.NotFound("bookmark content not found")
		}
	case item.Story == nil:
		return common.NotFound("bookmark content not found")
	}
	slog.InfoContext(ctx, "bookmark target verified")
	return nil
}
