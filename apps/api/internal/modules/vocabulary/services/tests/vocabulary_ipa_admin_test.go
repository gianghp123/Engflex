package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
)

func TestVocabularyItemService_Create_IPA(t *testing.T) {
	tests := []struct {
		name string
		ipa  string
		want string
	}{
		{name: "stored", ipa: "ˈpʌŋk.tʃu.əl", want: "ˈpʌŋk.tʃu.əl"},
		{name: "trimmed", ipa: "  ˈpʌŋk.tʃu.əl  ", want: "ˈpʌŋk.tʃu.əl"},
		{name: "empty stays empty", ipa: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := setupItem(t)
			repo.On("Create", mock.Anything, mock.MatchedBy(func(i *models.VocabularyItem) bool {
				return i.Details.IPA == tt.want
			})).Return(nil).Once()

			res, err := svc.Create(context.Background(), "user_1", requests.CreateVocabularyItem{
				Term: "punctual", CEFR: "B2", IPA: tt.ipa,
			})
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tt.want, res.Details.IPA)
		})
	}
}

func TestVocabularyItemService_CreateSystemEntry_IPA(t *testing.T) {
	svc, repo := setupItem(t)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(i *models.VocabularyItem) bool {
		return i.Details.IPA == "ˈpʌŋk.tʃu.əl"
	})).Return(nil).Once()

	res, err := svc.CreateSystemEntry(context.Background(), requests.CreateVocabularyItem{
		Term: "punctual", CEFR: "B2", IPA: "  ˈpʌŋk.tʃu.əl  ",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, "ˈpʌŋk.tʃu.əl", res.Details.IPA)
}

func TestVocabularyItemService_Update_IPA(t *testing.T) {
	set := "  ˈpʌŋk.tʃu.əl  "
	clear := "   "
	tests := []struct {
		name string
		item *models.VocabularyItem
		ipa  *string
		want string
	}{
		{
			name: "sets and trims",
			item: &models.VocabularyItem{ID: itemID, Details: models.VocabularyDetails{IPA: "old"}},
			ipa:  &set,
			want: "ˈpʌŋk.tʃu.əl",
		},
		{
			name: "nil leaves it unchanged",
			item: &models.VocabularyItem{ID: itemID, Details: models.VocabularyDetails{IPA: "old"}},
			want: "old",
		},
		{
			name: "empty clears it",
			item: &models.VocabularyItem{ID: itemID, Details: models.VocabularyDetails{IPA: "old"}},
			ipa:  &clear,
			want: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := setupItem(t)
			repo.On("GetByID", mock.Anything, itemID).Return(tt.item, nil).Once()
			repo.On("Update", mock.Anything, mock.Anything).Return(nil).Once()

			res, err := svc.Update(context.Background(), itemID, requests.UpdateVocabularyItem{IPA: tt.ipa})
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tt.want, res.Details.IPA)
		})
	}
}
