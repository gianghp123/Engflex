package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/utils"
)

func vocabItem(term string) *models.VocabularyItem {
	return &models.VocabularyItem{Term: term, CEFR: cefrPtr(enums.CEFRB1), Status: enums.PublishStatusPublished}
}

// TestVocabularyItemService_ListFuzzyFill pins the tier-2 search rule: fuzzy
// candidates are appended only on page 1, only for learner scope, only when the
// substring page is short, and never for a search shorter than 3 runes.
func TestVocabularyItemService_ListFuzzyFill(t *testing.T) {
	page := requests.ListVocabulary{ListParams: common.ListParams{Page: 1, PageSize: 4, Search: "runn"}}
	learnerFilter := repositories.VocabularyItemFilter{
		Search: "runn", OnlyPublished: true, Limit: 4, Offset: 0,
	}

	tests := []struct {
		name       string
		req        requests.ListVocabulary
		isAdmin    bool
		list       []*models.VocabularyItem
		prefix     []*models.VocabularyItem
		expectFill bool
		wantTerms  []string
	}{
		{
			name: "short page fills with near terms sorted by distance then length then key",
			req:  page,
			list: []*models.VocabularyItem{vocabItem("runner")},
			prefix: []*models.VocabularyItem{
				vocabItem("run"), vocabItem("runs"), vocabItem("runt"),
				vocabItem("running"), vocabItem("runner"),
			},
			expectFill: true,
			wantTerms:  []string{"runner", "runs", "runt", "run"},
		},
		{
			name:      "full page never asks for candidates",
			req:       requests.ListVocabulary{ListParams: common.ListParams{Page: 1, PageSize: 2, Search: "runn"}},
			list:      []*models.VocabularyItem{vocabItem("runner"), vocabItem("runnel")},
			wantTerms: []string{"runner", "runnel"},
		},
		{
			name:      "page two never asks for candidates",
			req:       requests.ListVocabulary{ListParams: common.ListParams{Page: 2, PageSize: 4, Search: "runn"}},
			list:      []*models.VocabularyItem{vocabItem("runner")},
			wantTerms: []string{"runner"},
		},
		{
			name:      "short search never asks for candidates",
			req:       requests.ListVocabulary{ListParams: common.ListParams{Page: 1, PageSize: 4, Search: "ru"}},
			list:      []*models.VocabularyItem{vocabItem("runner")},
			wantTerms: []string{"runner"},
		},
		{
			name:      "admin scope never asks for candidates",
			req:       page,
			isAdmin:   true,
			list:      []*models.VocabularyItem{vocabItem("runner")},
			wantTerms: []string{"runner"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mockRepo := setupItem(t)
			f := learnerFilter
			f.Search = tt.req.Search
			f.Limit = tt.req.PageSize
			f.Offset = utils.Offset(tt.req.Page, tt.req.PageSize)
			f.OnlyPublished = !tt.isAdmin
			mockRepo.On("List", mock.Anything, f).Return(tt.list, nil).Once()
			mockRepo.On("Count", mock.Anything, f).Return(int64(len(tt.list)), nil).Once()
			if tt.expectFill {
				mockRepo.On("ListByTermKeyPrefix", mock.Anything, "run", 300).Return(tt.prefix, nil).Once()
			}

			items, total, err := svc.List(context.Background(), tt.req, tt.isAdmin)
			require.NoError(t, err)
			assert.Equal(t, int64(len(tt.wantTerms)), total)
			terms := make([]string, len(items))
			for i, it := range items {
				terms[i] = it.Term
			}
			assert.Equal(t, tt.wantTerms, terms)
		})
	}
}

func TestVocabularyItemService_ListFuzzyFillRepoError(t *testing.T) {
	svc, mockRepo := setupItem(t)
	req := requests.ListVocabulary{ListParams: common.ListParams{Page: 1, PageSize: 4, Search: "runn"}}
	f := repositories.VocabularyItemFilter{Search: "runn", OnlyPublished: true, Limit: 4, Offset: 0}
	mockRepo.On("List", mock.Anything, f).Return([]*models.VocabularyItem{vocabItem("runner")}, nil).Once()
	mockRepo.On("Count", mock.Anything, f).Return(int64(1), nil).Once()
	mockRepo.On("ListByTermKeyPrefix", mock.Anything, "run", 300).Return(nil, assert.AnError).Once()

	_, _, err := svc.List(context.Background(), req, false)
	require.Error(t, err)
}

func cefrPtr(v enums.CEFR) *enums.CEFR { return &v }
