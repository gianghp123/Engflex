package services

import (
	"context"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/utils"
)

func (s *CatalogService) CreateCategory(ctx context.Context, req requests.CreateCategory) (*models.ExamCategory, error) {
	if strings.TrimSpace(req.Slug) == "" || strings.TrimSpace(req.Title) == "" {
		return nil, common.BadRequest("slug and title are required")
	}
	if strings.TrimSpace(req.Slug) == "history" {
		return nil, common.BadRequest(`slug "history" is reserved by the exam history route`)
	}
	if req.Type != enums.ExamTypeTOEIC && req.Type != enums.ExamTypeIELTS {
		return nil, common.BadRequest("invalid exam type")
	}
	if req.SubType != nil {
		if *req.SubType != enums.ExamSubTypeAcademic && *req.SubType != enums.ExamSubTypeGeneralTraining {
			return nil, common.BadRequest("invalid exam subtype")
		}
		if req.Type != enums.ExamTypeIELTS {
			return nil, common.BadRequest("subType is only supported for IELTS")
		}
	}
	category := &models.ExamCategory{}
	if err := utils.Map(category, req); err != nil {
		logger.Report(ctx, "map create exam category failed", err)
		return nil, common.Internal()
	}
	if err := s.categories.Create(ctx, category); err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "create exam category failed", appErr, "slug", req.Slug)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam category created", "categoryID", category.ID)
	return category, nil
}

func (s *CatalogService) UpdateCategory(ctx context.Context, id string, req requests.UpdateCategory) (*models.ExamCategory, error) {
	slug := strings.TrimSpace(req.Slug)
	title := strings.TrimSpace(req.Title)
	if slug == "" || title == "" {
		return nil, common.BadRequest("slug and title are required")
	}
	if slug == "history" {
		return nil, common.BadRequest(`slug "history" is reserved by the exam history route`)
	}
	if !slugPattern.MatchString(slug) {
		return nil, common.BadRequest("slug must be lowercase words separated by single hyphens")
	}
	existing, err := s.categories.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "load exam category for update failed", appErr, "categoryID", id)
		return nil, appErr
	}
	if req.SubType != nil {
		if *req.SubType != enums.ExamSubTypeAcademic && *req.SubType != enums.ExamSubTypeGeneralTraining {
			return nil, common.BadRequest("invalid exam subtype")
		}
		if existing.Type != enums.ExamTypeIELTS {
			return nil, common.BadRequest("subType is only supported for IELTS")
		}
	}
	if slug != existing.Slug {
		count, err := s.categories.CountTests(ctx, id)
		if err != nil {
			appErr := common.FromDBError(err, "exam category")
			logger.Report(ctx, "count exam tests for category update failed", appErr, "categoryID", id)
			return nil, appErr
		}
		if count > 0 {
			return nil, common.Conflict("cannot change category slug while exam tests exist")
		}
	}
	existing.Slug = slug
	existing.Title = title
	if existing.Type == enums.ExamTypeIELTS {
		existing.SubType = req.SubType
	} else {
		existing.SubType = nil
	}
	if err := s.categories.Update(ctx, existing); err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "update exam category failed", appErr, "categoryID", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "exam category updated", "categoryID", existing.ID)
	return existing, nil
}

func (s *CatalogService) DeleteCategory(ctx context.Context, id string) error {
	if _, err := s.categories.GetByID(ctx, id); err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "load exam category for delete failed", appErr, "categoryID", id)
		return appErr
	}
	count, err := s.categories.CountTests(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "count exam tests for category delete failed", appErr, "categoryID", id)
		return appErr
	}
	if count > 0 {
		return common.Conflict("cannot delete category while exam tests exist")
	}
	if err := s.categories.Delete(ctx, id); err != nil {
		appErr := common.FromDBError(err, "exam category")
		logger.Report(ctx, "delete exam category failed", appErr, "categoryID", id)
		return appErr
	}
	slog.InfoContext(ctx, "exam category deleted", "categoryID", id)
	return nil
}
