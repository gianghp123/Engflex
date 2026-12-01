package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/services"
)

func TestVocabularyDeckItemService_Create_UnknownDeckNamesDeck(t *testing.T) {
	owner := "user_1"
	itemRepo := mocks.NewMockVocabularyDeckItemRepository(t)
	deckRepo := mocks.NewMockVocabularyDeckRepository(t)
	deckRepo.On("GetByID", mock.Anything, deckID).
		Return(&models.VocabularyDeck{ID: deckID, UserID: owner}, nil)
	itemRepo.On("Create", mock.Anything, mock.Anything).
		Return(&pgconn.PgError{Code: "23503"})
	svc := services.NewVocabularyDeckItemService(itemRepo, deckRepo)

	res, err := svc.Create(context.Background(), owner, false, requests.CreateVocabularyDeckItem{DeckID: deckID, Phrase: "hi", Meaning: "chao"})

	require.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "referenced vocabulary deck not found")
}

func TestVocabularyDeckItemService_CreateRejectsBothSources(t *testing.T) {
	owner := "user_1"
	exerciseID := "22222222-2222-2222-2222-222222222222"
	transcriptID := "33333333-3333-3333-3333-333333333333"
	itemRepo := mocks.NewMockVocabularyDeckItemRepository(t)
	deckRepo := mocks.NewMockVocabularyDeckRepository(t)
	svc := services.NewVocabularyDeckItemService(itemRepo, deckRepo)

	res, err := svc.Create(context.Background(), owner, false, requests.CreateVocabularyDeckItem{
		DeckID: deckID, Phrase: "hi", Meaning: "chao",
		VideoExerciseID: &exerciseID, VideoTranscriptID: &transcriptID,
	})

	require.Error(t, err)
	assert.Nil(t, res)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, 400, appErr.Status)
	itemRepo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}
