package services

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/utils"
)

type CommentService interface {
	// List returns one page of root comments with their replies attached,
	// plus the total number of roots for pagination.
	List(ctx context.Context, target repositories.CommentTarget, limit, offset int) ([]*models.Comment, int64, error)
	Create(ctx context.Context, userID string, target repositories.CommentTarget, parentID *string, body string) (*models.Comment, error)
	Update(ctx context.Context, userID, id, body string) (*models.Comment, error)
	Delete(ctx context.Context, userID, id string) error
}

type commentService struct {
	repo      repositories.CommentRepository
	examTests repositories.ExamTestRepository
}

func NewCommentService(repo repositories.CommentRepository, examTests repositories.ExamTestRepository) CommentService {
	return &commentService{repo: repo, examTests: examTests}
}

func (s *commentService) List(ctx context.Context, target repositories.CommentTarget, limit, offset int) ([]*models.Comment, int64, error) {
	roots, total, err := s.repo.ListRoots(ctx, target, limit, offset)
	if err != nil {
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "list comments failed", appErr)
		return nil, 0, appErr
	}
	if len(roots) == 0 {
		return roots, total, nil
	}

	ids := make([]string, 0, len(roots))
	for _, root := range roots {
		ids = append(ids, root.ID)
	}
	replies, err := s.repo.ListReplies(ctx, ids)
	if err != nil {
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "list comment replies failed", appErr)
		return nil, 0, appErr
	}

	byParent := make(map[string][]*models.Comment, len(roots))
	for _, reply := range replies {
		if reply.ParentID == nil {
			continue
		}
		byParent[*reply.ParentID] = append(byParent[*reply.ParentID], reply)
	}
	for _, root := range roots {
		root.Replies = byParent[root.ID]
	}

	slog.InfoContext(ctx, "comments listed", "roots", len(roots), "replies", len(replies))
	return roots, total, nil
}

func (s *commentService) Create(ctx context.Context, userID string, target repositories.CommentTarget, parentID *string, body string) (*models.Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, common.BadRequest("comment body is required")
	}
	if err := target.Validate(); err != nil {
		return nil, common.BadRequest("exactly one comment target is required")
	}

	// One level of threading. The column and its FK would nest forever, so
	// this is the only thing stopping a reply-to-a-reply; it also catches a
	// parent that belongs to a different thread, which would otherwise
	// smuggle a comment onto content it was never posted against.
	if parentID != nil {
		parent, err := s.repo.GetByID(ctx, *parentID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, common.NotFound("parent comment not found")
			}
			appErr := common.FromDBError(err, "comment")
			logger.Report(ctx, "load parent comment failed", appErr, "parentID", *parentID)
			return nil, appErr
		}
		if parent.ParentID != nil {
			return nil, common.BadRequest("replies cannot be nested further")
		}
		parentTarget := repositories.CommentTarget{
			LessonID: parent.LessonID, VideoExerciseID: parent.VideoExerciseID,
			StoryID: parent.StoryID, ExamTestID: parent.ExamTestID,
		}
		if !sameCommentTarget(parentTarget, target) {
			return nil, common.BadRequest("parent comment belongs to different content")
		}
		if parent.ExamTestID != nil {
			capped, err := s.examCommentCapApplies(ctx, *parent.ExamTestID)
			if err != nil {
				return nil, err
			}
			if capped {
				replies, err := s.repo.CountByParent(ctx, *parentID)
				if err != nil {
					appErr := common.FromDBError(err, "comment")
					logger.Report(ctx, "count replies for reply cap failed", appErr, "parentID", *parentID)
					return nil, appErr
				}
				if replies >= common.MaxExamCommentReplies {
					return nil, common.UnprocessableEntity("this comment already has the maximum number of replies")
				}
			}
		}
	}

	m := &models.Comment{UserID: userID, Body: body, ParentID: parentID}
	if err := utils.Map(m, target); err != nil {
		logger.Report(ctx, "map create comment failed", err)
		return nil, common.Internal()
	}
	if err := s.repo.Create(ctx, m); err != nil {
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "create comment failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "comment created", "id", m.ID, "isReply", parentID != nil)
	return m, nil
}

func (s *commentService) Update(ctx context.Context, userID, id, body string) (*models.Comment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, common.BadRequest("comment body is required")
	}
	existing, err := s.owned(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateBody(ctx, id, body); err != nil {
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "update comment failed", appErr, "id", id)
		return nil, appErr
	}
	existing.Body = body
	slog.InfoContext(ctx, "comment updated", "id", id)
	return existing, nil
}

func (s *commentService) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.owned(ctx, userID, id); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "delete comment failed", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "comment deleted", "id", id)
	return nil
}

// owned loads a comment and asserts the caller wrote it. Admins are not
// exempt: moderation is deliberately out of scope for this feature, so there
// is no role that can edit someone else's words.
func (s *commentService) owned(ctx context.Context, userID, id string) (*models.Comment, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, common.NotFound("comment not found")
		}
		appErr := common.FromDBError(err, "comment")
		logger.Report(ctx, "load comment failed", appErr, "id", id)
		return nil, appErr
	}
	if m.UserID != userID {
		return nil, common.Forbidden("not your comment")
	}
	return m, nil
}

// examCommentCapApplies reports whether a reply to this exam test's
// comment thread is subject to common.MaxExamCommentReplies — TOEIC and
// IELTS discussion threads see the heaviest traffic, so only those two
// exam types cap; lessons/videos/stories and other exam types do not.
func (s *commentService) examCommentCapApplies(ctx context.Context, examTestID string) (bool, error) {
	test, err := s.examTests.GetByID(ctx, examTestID, false)
	if err != nil {
		appErr := common.FromDBError(err, "exam test")
		logger.Report(ctx, "load exam test for reply cap check failed", appErr, "examTestID", examTestID)
		return false, appErr
	}
	if test.Category == nil {
		return false, nil
	}
	return test.Category.Type == enums.ExamTypeTOEIC || test.Category.Type == enums.ExamTypeIELTS, nil
}

func sameCommentTarget(a, b repositories.CommentTarget) bool {
	return ptrEq(a.LessonID, b.LessonID) &&
		ptrEq(a.VideoExerciseID, b.VideoExerciseID) &&
		ptrEq(a.StoryID, b.StoryID) &&
		ptrEq(a.ExamTestID, b.ExamTestID)
}

func ptrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
