package tests

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/dictionary"
	dictionarymocks "engflex-api/internal/dictionary/mocks"
	"engflex-api/internal/modules/vocabulary/services"
)

func TestVocabularyIPAService_Get(t *testing.T) {
	const user = "user_1"
	tests := []struct {
		name        string
		term        string
		item        *models.VocabularyItem
		itemErr     error
		providerIPA string
		providerErr error
		want        string
		wantErr     int
	}{
		{name: "blank is 400", term: "  ", wantErr: http.StatusBadRequest},
		{
			name:    "over-long term is 400",
			term:    strings.Repeat("a", 300),
			wantErr: http.StatusBadRequest,
		},
		{
			name: "saved details ipa wins",
			term: "punctual",
			item: &models.VocabularyItem{
				ID:      "33333333-3333-3333-3333-333333333333",
				Details: models.VocabularyDetails{IPA: "ˈpʌŋktʃuəl"},
			},
			want: "ˈpʌŋktʃuəl",
		},
		{
			name: "miss falls back to provider",
			term: "punctual", itemErr: gorm.ErrRecordNotFound,
			providerIPA: "ˈpʌŋktʃuəl", want: "ˈpʌŋktʃuəl",
		},
		{
			name: "provider no ipa returns empty",
			term: "give up", itemErr: gorm.ErrRecordNotFound,
			providerErr: dictionary.ErrNoIPA, want: "",
		},
		{
			name: "provider failure is 503",
			term: "punctual", itemErr: gorm.ErrRecordNotFound,
			providerErr: errors.New("down"), wantErr: http.StatusServiceUnavailable,
		},
		{
			name: "db error is 500",
			term: "punctual", itemErr: errors.New("db down"),
			wantErr: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := mocks.NewMockVocabularyItemRepository(t)
			client := dictionarymocks.NewMockClient(t)
			if tt.wantErr == http.StatusBadRequest {
				svc := services.NewVocabularyIPAService(items, client)
				_, err := svc.Get(context.Background(), user, tt.term)
				requireAppError(t, err, http.StatusBadRequest)
				return
			}

			items.On("GetVisibleByTermKey", mock.Anything, user, mock.Anything).
				Return(tt.item, tt.itemErr).Once()
			if tt.itemErr == gorm.ErrRecordNotFound {
				client.On("IPA", mock.Anything, mock.Anything).
					Return(tt.providerIPA, tt.providerErr).Once()
			}

			svc := services.NewVocabularyIPAService(items, client)
			got, err := svc.Get(context.Background(), user, tt.term)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
