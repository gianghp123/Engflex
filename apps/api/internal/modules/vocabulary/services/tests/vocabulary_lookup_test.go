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
				got, saved, matched, err := svc.Lookup(context.Background(), user, tt.term)
				requireAppError(t, err, http.StatusBadRequest)
				assert.Nil(t, got)
				assert.False(t, saved)
				assert.Empty(t, matched)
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
			got, saved, matched, err := svc.Lookup(context.Background(), user, tt.term)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Empty(t, matched)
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

// TestVocabularyItemService_LookupResolvesBaseForms pins the resolution order:
// the exact term key always wins; only a miss walks BaseFormCandidates, and the
// surface form that resolved is reported as matchedForm.
func TestVocabularyItemService_LookupResolvesBaseForms(t *testing.T) {
	const user = "user_1"

	runItem := &models.VocabularyItem{ID: "33333333-3333-3333-3333-333333333333", Term: "run"}
	childItem := &models.VocabularyItem{ID: "44444444-4444-4444-4444-444444444444", Term: "child"}
	studyItem := &models.VocabularyItem{ID: "55555555-5555-5555-5555-555555555555", Term: "study"}
	foundItem := &models.VocabularyItem{ID: "66666666-6666-6666-6666-666666666666", Term: "found"}

	tests := []struct {
		name        string
		term        string
		exact       *models.VocabularyItem
		base        map[string]*models.VocabularyItem
		wantTerm    string
		wantMatched string
	}{
		{
			name: "exact key wins over base candidates", term: "found", exact: foundItem,
			base: map[string]*models.VocabularyItem{"find": {Term: "find"}}, wantTerm: "found",
		},
		{
			name: "inflected resolves to base headword", term: "running",
			base: map[string]*models.VocabularyItem{"run": runItem}, wantTerm: "run", wantMatched: "running",
		},
		{
			name: "irregular resolves", term: "children",
			base: map[string]*models.VocabularyItem{"child": childItem}, wantTerm: "child", wantMatched: "children",
		},
		{
			name: "first candidate order wins", term: "studies",
			base:     map[string]*models.VocabularyItem{"study": studyItem, "studie": {Term: "studie"}},
			wantTerm: "study", wantMatched: "studies",
		},
		{name: "miss stays a silent miss", term: "zzzqqq"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			itemRepo := mocks.NewMockVocabularyItemRepository(t)
			userRepo := mocks.NewMockUserVocabularyRepository(t)
			key := utils.TermKey(tt.term)

			if tt.exact != nil {
				itemRepo.On("GetVisibleByTermKey", mock.Anything, user, key).Return(tt.exact, nil).Once()
			} else {
				itemRepo.On("GetVisibleByTermKey", mock.Anything, user, key).Return(nil, gorm.ErrRecordNotFound).Once()
				for _, candidate := range utils.BaseFormCandidates(key) {
					if hit, ok := tt.base[candidate]; ok {
						itemRepo.On("GetVisibleByTermKey", mock.Anything, user, candidate).Return(hit, nil).Once()
						break
					}
					itemRepo.On("GetVisibleByTermKey", mock.Anything, user, candidate).Return(nil, gorm.ErrRecordNotFound).Once()
				}
			}
			if tt.wantTerm != "" {
				userRepo.On("Get", mock.Anything, user, mock.Anything).Return(nil, gorm.ErrRecordNotFound).Once()
			}

			svc := services.NewVocabularyItemService(itemRepo, userRepo)
			got, saved, matched, err := svc.Lookup(context.Background(), user, tt.term)
			require.NoError(t, err)
			assert.False(t, saved)
			if tt.wantTerm == "" {
				assert.Nil(t, got)
				assert.Empty(t, matched)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.wantTerm, got.Term)
			assert.Equal(t, tt.wantMatched, matched)
		})
	}
}
