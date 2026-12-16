package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/services"
)

func setupVocabularyCategory(t *testing.T) (services.VocabularyCategoryService, *mocks.MockVocabularyCategoryRepository, *mocks.MockVocabularyDeckRepository) {
	t.Helper()
	mockRepo := mocks.NewMockVocabularyCategoryRepository(t)
	decksMock := mocks.NewMockVocabularyDeckRepository(t)
	svc := services.NewVocabularyCategoryService(mockRepo, decksMock)
	return svc, mockRepo, decksMock
}

// An admin caller also gets the delete-impact block (B9): a decks count
// computed alongside the category.
func TestVocabularyCategoryService_GetByID_AdminGetsUsageBlock(t *testing.T) {
	categoryID := "11111111-1111-1111-1111-111111111111"
	category := &models.VocabularyCategory{ID: categoryID, Name: "Business"}

	svc, mockRepo, decksMock := setupVocabularyCategory(t)
	mockRepo.On("GetByID", mock.Anything, categoryID).Return(category, nil)
	decksMock.On("CountByCategory", mock.Anything, categoryID).Return(int64(5), nil)

	got, err := svc.GetByID(context.Background(), categoryID, true)
	require.NoError(t, err)
	require.Len(t, got.Usage, 1)
	require.Equal(t, int64(5), got.Usage[0].Count)
}

func TestVocabularyCategoryService_GetByID_NonAdminNoUsageBlock(t *testing.T) {
	categoryID := "11111111-1111-1111-1111-111111111111"
	category := &models.VocabularyCategory{ID: categoryID, Name: "Business"}

	svc, mockRepo, _ := setupVocabularyCategory(t)
	mockRepo.On("GetByID", mock.Anything, categoryID).Return(category, nil)

	got, err := svc.GetByID(context.Background(), categoryID, false)
	require.NoError(t, err)
	require.Nil(t, got.Usage)
}
