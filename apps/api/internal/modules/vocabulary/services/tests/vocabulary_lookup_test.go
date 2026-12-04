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

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/utils"
)

func TestVocabularyItemService_Lookup(t *testing.T) {
	const user = "user_1"
	personal := "11111111-1111-1111-1111-111111111111"
	curated := "22222222-2222-2222-2222-222222222222"

	personalItem := &models.VocabularyItem{ID: personal, Term: "bank", CreatedByUserID: strPtr(user)}
	curatedItem := &models.VocabularyItem{ID: curated, Term: "bank"}

	tests := []struct {
		name      string
		term      string
		item      *models.VocabularyItem
		itemErr   error
		state     *models.UserVocabulary
		stateErr  error
		wantItem  bool
		wantSaved bool
		wantErr   int
	}{
		{name: "blank term is a 400", term: "   ", wantErr: http.StatusBadRequest},
		{
			name:    "overlong term is a 400",
			term:    strings.Repeat("a", common.TermMaxLength+1),
			wantErr: http.StatusBadRequest,
		},
		{name: "miss returns no item", term: "serendipity", itemErr: gorm.ErrRecordNotFound},
		{
			name:     "personal hit, saved",
			term:     "  Bank  ",
			item:     personalItem,
			state:    &models.UserVocabulary{UserID: user, ItemID: personal},
			wantItem: true, wantSaved: true,
		},
		{
			name: "curated hit, not saved",
			term: "bank", item: curatedItem, stateErr: gorm.ErrRecordNotFound,
			wantItem: true, wantSaved: false,
		},
		{
			name: "curated hit, saved",
			term: "bank", item: curatedItem,
			state:    &models.UserVocabulary{UserID: user, ItemID: curated},
			wantItem: true, wantSaved: true,
		},
		{name: "repo error is a 500", term: "bank", itemErr: errors.New("boom"), wantErr: http.StatusInternalServerError},
		{name: "state error is a 500", term: "bank", item: curatedItem, stateErr: errors.New("boom"), wantErr: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			itemRepo := mocks.NewMockVocabularyItemRepository(t)
			userRepo := mocks.NewMockUserVocabularyRepository(t)
			if tt.wantErr == http.StatusBadRequest {
				// No DB access on a validation failure.
				svc := services.NewVocabularyItemService(itemRepo, userRepo)
				got, saved, err := svc.Lookup(context.Background(), user, tt.term)
				requireAppError(t, err, http.StatusBadRequest)
				assert.Nil(t, got)
				assert.False(t, saved)
				return
			}

			// The mock expects the normalized key the service actually queries
			// with (brief's literal "bank" only matches the hit cases; the
			// miss case looks up "serendipity").
			itemRepo.On("GetVisibleByTermKey", mock.Anything, user, utils.TermKey(tt.term)).
				Return(tt.item, tt.itemErr)
			if tt.item != nil {
				userRepo.On("Get", mock.Anything, user, tt.item.ID).
					Return(tt.state, tt.stateErr)
			}
			svc := services.NewVocabularyItemService(itemRepo, userRepo)
			got, saved, err := svc.Lookup(context.Background(), user, tt.term)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			if !tt.wantItem {
				assert.Nil(t, got)
				assert.False(t, saved)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.item.ID, got.ID)
			assert.Equal(t, tt.wantSaved, saved)
		})
	}
}
