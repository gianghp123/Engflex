package tests

import (
	"testing"

	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupDeck(t *testing.T) (services.VocabularyDeckService, *mocks.MockVocabularyDeckRepository, *mocks.MockVocabularyDeckItemRepository) {
	t.Helper()
	mockRepo := mocks.NewMockVocabularyDeckRepository(t)
	itemsMock := mocks.NewMockVocabularyDeckItemRepository(t)
	svc := services.NewVocabularyDeckService(mockRepo, itemsMock)
	return svc, mockRepo, itemsMock
}

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}
