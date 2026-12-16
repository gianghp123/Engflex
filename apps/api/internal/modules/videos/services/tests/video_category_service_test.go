package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/videos/dtos/requests"
)

func TestVideoCategoryService_Create(t *testing.T) {
	tests := []struct {
		name       string
		input      requests.CreateVideoCategory
		setupMock  func(m *mocks.MockVideoCategoryRepository)
		wantErr    bool
		wantStatus int
	}{
		{
			name:  "success: creates category",
			input: requests.CreateVideoCategory{Slug: "grammar", Name: "Grammar"},
			setupMock: func(m *mocks.MockVideoCategoryRepository) {
				m.On("Create", mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						cat := args.Get(1).(*models.VideoCategory)
						cat.ID = "11111111-1111-1111-1111-111111111111"
					}).
					Return(nil)
			},
			wantErr: false,
		},
		{
			name:  "conflict: duplicate name returns 409",
			input: requests.CreateVideoCategory{Slug: "grammar", Name: "Grammar"},
			setupMock: func(m *mocks.MockVideoCategoryRepository) {
				m.On("Create", mock.Anything, mock.Anything).
					Return(&pgconn.PgError{Code: "23505"})
			},
			wantErr:    true,
			wantStatus: http.StatusConflict,
		},
		{
			name:  "internal: db error returns 500",
			input: requests.CreateVideoCategory{Slug: "grammar", Name: "Grammar"},
			setupMock: func(m *mocks.MockVideoCategoryRepository) {
				m.On("Create", mock.Anything, mock.Anything).
					Return(errors.New("db connection failure"))
			},
			wantErr:    true,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mockRepo, _ := setup(t)
			tt.setupMock(mockRepo)

			res, err := svc.Create(context.Background(), tt.input)

			if tt.wantErr {
				requireAppError(t, err, tt.wantStatus)
				assert.Nil(t, res)
			} else {
				require.NoError(t, err)
				require.NotNil(t, res)
				assert.Equal(t, "11111111-1111-1111-1111-111111111111", res.ID)
				assert.Equal(t, tt.input.Name, res.Name)
			}
		})
	}
}

// An admin caller also gets the delete-impact block (B2/B9): an exercises
// count computed alongside the category.
func TestVideoCategoryService_GetByID_AdminGetsUsageBlock(t *testing.T) {
	categoryID := "11111111-1111-1111-1111-111111111111"
	category := &models.VideoCategory{ID: categoryID, Slug: "grammar", Name: "Grammar"}

	svc, mockRepo, exercisesMock := setup(t)
	mockRepo.On("GetByID", mock.Anything, categoryID).Return(category, nil)
	exercisesMock.On("Count", mock.Anything, repositories.VideoExerciseFilter{CategoryID: categoryID}).
		Return(int64(4), nil)

	got, err := svc.GetByID(context.Background(), categoryID, true)
	require.NoError(t, err)
	require.Len(t, got.Usage, 1)
	assert.Equal(t, int64(4), got.Usage[0].Count)
}

func TestVideoCategoryService_GetByID_NonAdminNoUsageBlock(t *testing.T) {
	categoryID := "11111111-1111-1111-1111-111111111111"
	category := &models.VideoCategory{ID: categoryID, Slug: "grammar", Name: "Grammar"}

	svc, mockRepo, _ := setup(t)
	mockRepo.On("GetByID", mock.Anything, categoryID).Return(category, nil)

	got, err := svc.GetByID(context.Background(), categoryID, false)
	require.NoError(t, err)
	assert.Nil(t, got.Usage)
}

func TestVideoCategoryService_ListWithPreview(t *testing.T) {
	categories := []*models.VideoCategoryCatalog{{VideoCategory: models.VideoCategory{ID: "55555555-0000-4000-8000-000000000001", Slug: "movie-short-clip", Name: "Movie short clip"}, VideoCount: 10}}

	tests := []struct {
		name          string
		previewK      int
		onlyPublished bool
		wantRepoK     int
		repoErr       error
		wantStatus    int
	}{
		{name: "non-positive falls back to the default", previewK: 0, wantRepoK: common.VideoPreviewDefault},
		{name: "above the ceiling is clamped to the max", previewK: common.VideoPreviewMax + 1, wantRepoK: common.VideoPreviewMax},
		{name: "in-range value passes through", previewK: 6, wantRepoK: 6},
		{name: "learner scope forwards onlyPublished", previewK: 6, onlyPublished: true, wantRepoK: 6},
		{name: "repository failure maps to 500", previewK: 6, wantRepoK: 6, repoErr: errors.New("db connection failure"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mockRepo, _ := setup(t)
			wantFilter := repositories.VideoCategoryPreviewFilter{PreviewK: tt.wantRepoK, OnlyPublished: tt.onlyPublished}
			if tt.repoErr != nil {
				mockRepo.On("ListWithPreview", mock.Anything, wantFilter).Return(nil, tt.repoErr)
			} else {
				mockRepo.On("ListWithPreview", mock.Anything, wantFilter).Return(categories, nil)
			}

			got, err := svc.ListWithPreview(context.Background(), repositories.VideoCategoryPreviewFilter{PreviewK: tt.previewK, OnlyPublished: tt.onlyPublished})

			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got, len(categories))
		})
	}
}
