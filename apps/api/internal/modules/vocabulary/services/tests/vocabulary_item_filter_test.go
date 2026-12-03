package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/services"
)

func TestVocabularyItemService_List_ForwardsFilters(t *testing.T) {
	tests := []struct {
		name       string
		isAdmin    bool
		search     string
		cefr       enums.CEFR
		status     enums.PublishStatus
		wantStatus enums.PublishStatus
	}{
		{name: "admin keeps publish status", isAdmin: true, search: " web ", cefr: enums.CEFRB1, status: enums.PublishStatusDraft, wantStatus: enums.PublishStatusDraft},
		{name: "learner forces published and ignores draft", isAdmin: false, search: "web", cefr: enums.CEFRB1, status: enums.PublishStatusDraft, wantStatus: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockVocabularyItemRepository(t)
			userRepo := mocks.NewMockUserVocabularyRepository(t)
			svc := services.NewVocabularyItemService(repo, userRepo)
			want := repositories.VocabularyItemFilter{
				Search:        "web",
				CEFR:          enums.CEFRB1,
				Status:        tt.wantStatus,
				OnlyPublished: !tt.isAdmin,
				Limit:         5,
				Offset:        5,
			}
			repo.On("List", mock.Anything, want).Return([]*models.VocabularyItem{}, nil).Once()
			repo.On("Count", mock.Anything, want).Return(int64(0), nil).Once()

			_, _, err := svc.List(context.Background(), requests.ListVocabulary{
				ListParams:    common.ListParams{Search: tt.search, Page: 2, PageSize: 5},
				CEFR:          tt.cefr,
				PublishStatus: tt.status,
			}, tt.isAdmin)
			require.NoError(t, err)
		})
	}
}
