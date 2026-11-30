package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/utils"
)

func TestVocabularyDetailsIPA_RoundTrip(t *testing.T) {
	const (
		user   = "user_1"
		itemID = "33333333-3333-3333-3333-333333333333"
	)
	tests := []struct {
		name string
		ipa  string
		want string
	}{
		{name: "kept as stored", ipa: "ˈpʌŋk.tʃu.əl", want: "ˈpʌŋk.tʃu.əl"},
		{name: "trimmed", ipa: "  ˈpʌŋk.tʃu.əl  ", want: "ˈpʌŋk.tʃu.əl"},
		{
			name: "capped at 400 runes",
			ipa:  strings.Repeat("a", 500),
			want: strings.Repeat("a", 400),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			itemRepo := mocks.NewMockVocabularyItemRepository(t)
			userRepo := mocks.NewMockUserVocabularyRepository(t)
			var created *models.VocabularyItem

			itemRepo.On("GetVisibleByTermKey", mock.Anything, user, mock.Anything).
				Return(nil, gorm.ErrRecordNotFound).Once()
			itemRepo.On("Create", mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) {
					created = args.Get(1).(*models.VocabularyItem)
					created.ID = itemID
				}).
				Return(nil).Once()
			userRepo.On("Get", mock.Anything, user, itemID).
				Return(nil, gorm.ErrRecordNotFound).Once()
			userRepo.On("CountByUser", mock.Anything, user).Return(int64(0), nil).Once()
			userRepo.On("Upsert", mock.Anything, mock.Anything).Return(nil).Once()

			svc := services.NewVocabularyItemService(itemRepo, userRepo)
			_, err := svc.AddWord(context.Background(), user, requests.AddUserVocabularyWord{
				Term: "punctual", CEFR: "B2",
				Details: &requests.VocabularyDetails{IPA: tt.ipa},
			})
			require.NoError(t, err)
			require.NotNil(t, created)
			assert.Equal(t, tt.want, created.Details.IPA, "request -> model")

			var dto responses.VocabularyItem
			require.NoError(t, utils.Map(&dto, created))
			require.NotNil(t, dto.Details)
			assert.Equal(t, tt.want, dto.Details.IPA, "model -> response")
		})
	}
}
