package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/stories/services"
)

func TestListByIDsAppliesPublishedVisibility(t *testing.T) {
	ids := []string{
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		"33333333-3333-3333-3333-333333333333",
	}
	published := []*models.Story{
		{ID: ids[0], Status: enums.PublishStatusPublished},
		{ID: ids[1], Status: enums.PublishStatusPublished},
	}
	all := []*models.Story{
		{ID: ids[0], Status: enums.PublishStatusPublished},
		{ID: ids[1], Status: enums.PublishStatusPublished},
		{ID: ids[2], Status: enums.PublishStatusDraft},
	}

	tests := []struct {
		name        string
		isAdmin     bool
		onlyPublish bool
		mockReturn  []*models.Story
		mockErr     error
		wantLen     int
		wantStatus  int
	}{
		{
			name:        "learner sees published only",
			isAdmin:     false,
			onlyPublish: true,
			mockReturn:  published,
			wantLen:     2,
		},
		{
			name:        "admin sees drafts too",
			isAdmin:     true,
			onlyPublish: false,
			mockReturn:  all,
			wantLen:     3,
		},
		{
			name:        "db error maps to 500",
			isAdmin:     false,
			onlyPublish: true,
			mockErr:     gorm.ErrInvalidDB,
			wantStatus:  http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockStoryRepository(t)
			repo.EXPECT().ListByIDs(mock.Anything, ids, tt.onlyPublish).Return(tt.mockReturn, tt.mockErr).Once()
			svc := services.NewStoryService(repo, nil, mocks.NewMockBookmarkRepository(t), mocks.NewMockCommentRepository(t))

			got, err := svc.ListByIDs(context.Background(), ids, tt.isAdmin)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got, tt.wantLen)
		})
	}
}
