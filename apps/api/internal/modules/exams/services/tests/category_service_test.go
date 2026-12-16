package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/services"
)

func TestCatalogService_UpdateCategory(t *testing.T) {
	catID := "11111111-1111-1111-1111-111111111111"
	academic := enums.ExamSubTypeAcademic
	general := enums.ExamSubTypeGeneralTraining

	tests := []struct {
		name       string
		existing   *models.ExamCategory
		getErr     error
		testsCount int64
		req        requests.UpdateCategory
		wantStatus int
		wantSlug   string
		wantSub    *enums.ExamSubType
	}{
		{
			name:     "updates IELTS title and subtype without slug change",
			existing: &models.ExamCategory{ID: catID, Slug: "ielts-academic", Title: "Old", Type: enums.ExamTypeIELTS, SubType: &academic},
			req:      requests.UpdateCategory{Slug: "ielts-academic", Title: "IELTS Academic 2026", SubType: &general},
			wantSlug: "ielts-academic",
			wantSub:  &general,
		},
		{
			name:       "allows slug change when category has zero tests",
			existing:   &models.ExamCategory{ID: catID, Slug: "old-slug", Title: "Old", Type: enums.ExamTypeTOEIC},
			testsCount: 0,
			req:        requests.UpdateCategory{Slug: "new-slug", Title: "New"},
			wantSlug:   "new-slug",
		},
		{
			name:       "blocks slug change when category has tests",
			existing:   &models.ExamCategory{ID: catID, Slug: "ets-2024", Title: "ETS 2024", Type: enums.ExamTypeTOEIC},
			testsCount: 3,
			req:        requests.UpdateCategory{Slug: "ets-2025", Title: "ETS 2025"},
			wantStatus: http.StatusConflict,
		},
		{
			name:       "rejects subtype on TOEIC category",
			existing:   &models.ExamCategory{ID: catID, Slug: "ets-2024", Title: "ETS 2024", Type: enums.ExamTypeTOEIC},
			req:        requests.UpdateCategory{Slug: "ets-2024", Title: "ETS 2024", SubType: &academic},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects reserved history slug",
			existing:   &models.ExamCategory{ID: catID, Slug: "ets-2024", Title: "ETS 2024", Type: enums.ExamTypeTOEIC},
			req:        requests.UpdateCategory{Slug: "history", Title: "History"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "returns 404 when category missing",
			getErr:     gorm.ErrRecordNotFound,
			req:        requests.UpdateCategory{Slug: "ets-2024", Title: "ETS 2024"},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cats := mocks.NewMockExamCategoryRepository(t)
			testsRepo := mocks.NewMockExamTestRepository(t)

			if tt.req.Slug != "history" {
				cats.EXPECT().GetByID(mock.Anything, catID).Return(tt.existing, tt.getErr).Once()
			}
			if tt.existing != nil && tt.req.Slug != "history" && !(tt.req.SubType != nil && tt.existing.Type != enums.ExamTypeIELTS) {
				if tt.req.Slug != tt.existing.Slug {
					cats.EXPECT().CountTests(mock.Anything, catID).Return(tt.testsCount, nil).Once()
				}
				if tt.wantStatus == 0 {
					cats.EXPECT().Update(mock.Anything, mock.AnythingOfType("*models.ExamCategory")).Return(nil).Once()
				}
			}

			svc := services.NewCatalogService(cats, testsRepo, nil)
			got, err := svc.UpdateCategory(context.Background(), catID, tt.req)
			if tt.wantStatus != 0 {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantStatus, appErr.Status)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tt.wantSlug, got.Slug)
			assert.Equal(t, tt.req.Title, got.Title)
			assert.Equal(t, tt.wantSub, got.SubType)
		})
	}
}

func TestCatalogService_DeleteCategory(t *testing.T) {
	catID := "11111111-1111-1111-1111-111111111111"

	tests := []struct {
		name       string
		getErr     error
		testsCount int64
		wantStatus int
	}{
		{
			name:       "deletes empty category",
			testsCount: 0,
		},
		{
			name:       "rejects deleting non-empty category with 409",
			testsCount: 2,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "returns 404 when category missing",
			getErr:     gorm.ErrRecordNotFound,
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cats := mocks.NewMockExamCategoryRepository(t)
			testsRepo := mocks.NewMockExamTestRepository(t)

			if tt.getErr != nil {
				cats.EXPECT().GetByID(mock.Anything, catID).Return(nil, tt.getErr).Once()
			} else {
				cats.EXPECT().GetByID(mock.Anything, catID).Return(&models.ExamCategory{ID: catID}, nil).Once()
				cats.EXPECT().CountTests(mock.Anything, catID).Return(tt.testsCount, nil).Once()
				if tt.wantStatus == 0 {
					cats.EXPECT().Delete(mock.Anything, catID).Return(nil).Once()
				}
			}

			svc := services.NewCatalogService(cats, testsRepo, nil)
			err := svc.DeleteCategory(context.Background(), catID)
			if tt.wantStatus != 0 {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantStatus, appErr.Status)
				return
			}
			require.NoError(t, err)
		})
	}
}
