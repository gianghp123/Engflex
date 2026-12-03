package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/services"
)

func TestVocabularyDeckService_Update_Forbidden(t *testing.T) {
	owner := "user_1"
	other := "user_2"
	mockRepo := mocks.NewMockVocabularyDeckRepository(t)
	mockRepo.On("GetByID", mock.Anything, deckID).Return(&models.VocabularyDeck{ID: deckID, UserID: owner, Name: "Core"}, nil)
	svc := services.NewVocabularyDeckService(mockRepo)

	res, err := svc.Update(context.Background(), other, deckID, false, requests.UpdateVocabularyDeck{})

	requireAppError(t, err, http.StatusForbidden)
	assert.Nil(t, res)
}

// ListByUser must forward isAdmin to the repository unchanged — that's what
// lets an admin's deck list include every system deck (any status, any
// creator), not just their own. The mock's exact-args expectation fails
// loudly if the service drops or hardcodes the flag along the way.
func TestVocabularyDeckService_ListByUser_ForwardsIsAdmin(t *testing.T) {
	admin := "admin_1"
	mockRepo := mocks.NewMockVocabularyDeckRepository(t)
	mockRepo.On("ListByUser", mock.Anything, admin, true, 20, 0).
		Return([]*models.VocabularyDeck{}, nil)
	mockRepo.On("CountByUser", mock.Anything, admin, true).Return(int64(0), nil)
	svc := services.NewVocabularyDeckService(mockRepo)

	res, total, err := svc.ListByUser(context.Background(), admin, true, 20, 0)

	require.NoError(t, err)
	assert.Empty(t, res)
	assert.Zero(t, total)
}

func TestVocabularyDeckItemService_ListByDeck_EmptyReturns200(t *testing.T) {
	owner := "user_1"
	itemRepo := mocks.NewMockVocabularyDeckItemRepository(t)
	deckRepo := mocks.NewMockVocabularyDeckRepository(t)
	deckRepo.On("GetByID", mock.Anything, deckID).
		Return(&models.VocabularyDeck{ID: deckID, UserID: owner}, nil)
	itemRepo.On("ListByDeck", mock.Anything, deckID).Return(make([]*models.VocabularyDeckItem, 0), nil)
	svc := services.NewVocabularyDeckItemService(itemRepo, deckRepo)

	res, err := svc.ListByDeck(context.Background(), owner, deckID, false)

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Empty(t, res)
}

func TestVocabularyDeckItemService_Create_BadDeckID(t *testing.T) {
	itemRepo := mocks.NewMockVocabularyDeckItemRepository(t)
	deckRepo := mocks.NewMockVocabularyDeckRepository(t)
	deckRepo.On("GetByID", mock.Anything, mock.Anything).Return(nil, &common.InvalidIDError{Name: "deckId"})
	svc := services.NewVocabularyDeckItemService(itemRepo, deckRepo)

	res, err := svc.Create(context.Background(), "user_1", false, requests.CreateVocabularyDeckItem{DeckID: "11111111-1111-1111-1111-111111111111", Phrase: "hello", Meaning: "xin chao"})

	requireAppError(t, err, http.StatusBadRequest)
	assert.Nil(t, res)
}

func TestUserVocabularyService_Save_Idempotent(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	row := &models.UserVocabulary{UserID: userID, ItemID: itemID}
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{ID: itemID, Status: enums.PublishStatusPublished}, nil)
	repo.On("Upsert", mock.Anything, mock.Anything).Return(nil)
	repo.On("Get", mock.Anything, userID, itemID).Return(row, nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	for i := 0; i < 2; i++ {
		got, err := svc.Save(context.Background(), userID, requests.SaveUserVocabulary{ItemID: itemID, SourceType: "manual"})
		require.NoError(t, err)
		assert.Equal(t, itemID, got.ItemID)
	}
}

func TestUserVocabularyService_Save_BadItemID(t *testing.T) {
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, "11111111-1111-1111-1111-111111111111").
		Return(nil, &common.InvalidIDError{Name: "itemId"})
	svc := services.NewUserVocabularyService(repo, itemRepo)

	res, err := svc.Save(context.Background(), "user_1", requests.SaveUserVocabulary{ItemID: "11111111-1111-1111-1111-111111111111", SourceType: "manual"})

	requireAppError(t, err, http.StatusBadRequest)
	assert.Nil(t, res)
}

func TestUserVocabularyService_Save_DraftItemRejected(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{ID: itemID, Status: enums.PublishStatusDraft}, nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	res, err := svc.Save(context.Background(), userID, requests.SaveUserVocabulary{ItemID: itemID, SourceType: "manual"})

	requireAppError(t, err, http.StatusUnprocessableEntity)
	assert.Nil(t, res)
}

// TestUserVocabularyService_ListByUser_ReturnsItemAndTotal pins the fix for
// the vocabulary-hub bug: ListByUser must surface both the joined Item
// (fetched by the repo in one round trip, never a second catalog call) and
// the real total, so the controller can answer a Paginated envelope instead
// of the bare common.OK the old handler used — a response apiPage() on the
// frontend rejects outright when pagination is missing.
func TestUserVocabularyService_ListByUser_ReturnsItemAndTotal(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	repo.On("ListByUser", mock.Anything, userID, 20, 0).
		Return([]*models.UserVocabulary{
			{UserID: userID, ItemID: itemID, Item: &models.VocabularyItem{ID: itemID, Term: "ubiquitous"}},
		}, nil)
	repo.On("CountByUser", mock.Anything, userID).Return(int64(1), nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	items, total, err := svc.ListByUser(context.Background(), userID, 20, 0)

	require.NoError(t, err)
	require.Len(t, items, 1)
	require.NotNil(t, items[0].Item, "the joined item must ride along, not require a second fetch")
	assert.Equal(t, "ubiquitous", items[0].Item.Term)
	assert.Equal(t, int64(1), total)
}

func TestUserVocabularyService_ListByUser_ListStoreFailure(t *testing.T) {
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	repo.On("ListByUser", mock.Anything, "user_1", 20, 0).Return(nil, errors.New("db down"))
	svc := services.NewUserVocabularyService(repo, itemRepo)

	items, total, err := svc.ListByUser(context.Background(), "user_1", 20, 0)

	requireAppError(t, err, http.StatusInternalServerError)
	assert.Nil(t, items)
	assert.Zero(t, total)
}

func TestUserVocabularyService_ListByUser_CountStoreFailure(t *testing.T) {
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	repo.On("ListByUser", mock.Anything, "user_1", 20, 0).Return([]*models.UserVocabulary{}, nil)
	repo.On("CountByUser", mock.Anything, "user_1").Return(int64(0), errors.New("db down"))
	svc := services.NewUserVocabularyService(repo, itemRepo)

	items, total, err := svc.ListByUser(context.Background(), "user_1", 20, 0)

	requireAppError(t, err, http.StatusInternalServerError)
	assert.Nil(t, items)
	assert.Zero(t, total)
}

// TestUserVocabularyService_Save_NewSaveAtCapRejected pins MaxUserWords
// enforcement: a user already sitting at the cap must not be able to grow
// past it, or the same silent-overflow failure mode the catalog-join bug had
// recurs on the saved side once a user crosses 100 words.
func TestUserVocabularyService_Save_NewSaveAtCapRejected(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{ID: itemID, Status: enums.PublishStatusPublished}, nil)
	repo.On("Get", mock.Anything, userID, itemID).Return(nil, gorm.ErrRecordNotFound)
	repo.On("CountByUser", mock.Anything, userID).Return(int64(common.MaxUserWords), nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	res, err := svc.Save(context.Background(), userID, requests.SaveUserVocabulary{ItemID: itemID, SourceType: "manual"})

	requireAppError(t, err, http.StatusUnprocessableEntity)
	assert.Nil(t, res)
}

// TestUserVocabularyService_Save_NewSaveUnderCapAllowed is the mirror case:
// a genuinely new save below the cap must still go through the normal
// upsert-then-reread path untouched.
func TestUserVocabularyService_Save_NewSaveUnderCapAllowed(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	row := &models.UserVocabulary{UserID: userID, ItemID: itemID}
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{ID: itemID, Status: enums.PublishStatusPublished}, nil)
	repo.On("Get", mock.Anything, userID, itemID).Return(nil, gorm.ErrRecordNotFound).Once()
	repo.On("CountByUser", mock.Anything, userID).Return(int64(common.MaxUserWords-1), nil)
	repo.On("Upsert", mock.Anything, mock.Anything).Return(nil)
	repo.On("Get", mock.Anything, userID, itemID).Return(row, nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	got, err := svc.Save(context.Background(), userID, requests.SaveUserVocabulary{ItemID: itemID, SourceType: "manual"})

	require.NoError(t, err)
	assert.Equal(t, itemID, got.ItemID)
}

// TestUserVocabularyService_Save_ResaveAtCapAllowed: editing a word the user
// already saved must stay allowed even at the cap — the cap bounds distinct
// words, not edits to existing ones. CountByUser must never be called here:
// if it were, a learner at exactly 100 words could never touch their own
// rows again.
func TestUserVocabularyService_Save_ResaveAtCapAllowed(t *testing.T) {
	userID := "user_1"
	itemID := "11111111-1111-1111-1111-111111111111"
	row := &models.UserVocabulary{UserID: userID, ItemID: itemID}
	repo := mocks.NewMockUserVocabularyRepository(t)
	itemRepo := mocks.NewMockVocabularyItemRepository(t)
	itemRepo.On("GetByID", mock.Anything, itemID).Return(&models.VocabularyItem{ID: itemID, Status: enums.PublishStatusPublished}, nil)
	repo.On("Get", mock.Anything, userID, itemID).Return(row, nil)
	repo.On("Upsert", mock.Anything, mock.Anything).Return(nil)
	svc := services.NewUserVocabularyService(repo, itemRepo)

	got, err := svc.Save(context.Background(), userID, requests.SaveUserVocabulary{ItemID: itemID, SourceType: "manual", Note: nil})

	require.NoError(t, err)
	assert.Equal(t, itemID, got.ItemID)
	repo.AssertNotCalled(t, "CountByUser", mock.Anything, mock.Anything)
}
