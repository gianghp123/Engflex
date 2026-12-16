package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/exams/services"
)

// A soft delete never trips the attempts FK's RESTRICT, so the repository
// path is defense in depth only — the real guard is the attempts-count
// precheck below. This pins that defense in depth still maps 23503 to 409.
func TestAuthoringService_DeleteMapsFKToConflict(t *testing.T) {
	const testID = "cccccccc-0000-0000-0000-000000000003"
	categories := repomocks.NewMockExamCategoryRepository(t)
	repo := repomocks.NewMockExamTestRepository(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	repo.On("GetByID", mock.Anything, testID, false).Return(&models.ExamTestCatalog{
		ExamTest: models.ExamTest{ID: testID, CategoryID: authoringCategoryID, Category: toeicCategory()},
	}, nil)
	repo.On("CountOpenAttempts", mock.Anything, testID).Return(int64(0), nil)
	attempts.On("CountByExamTest", mock.Anything, testID).Return(int64(0), nil)
	repo.On("Delete", mock.Anything, testID).Return(&pgconn.PgError{Code: "23503"}).Once()
	svc := services.NewAuthoringService(categories, repo, attempts)

	err := svc.Delete(context.Background(), testID)
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "exam test is in use and cannot be deleted")
}

// The real guard (B7): once Delete becomes a soft delete, the attempts
// precheck is what blocks deleting a test someone has already attempted,
// even if that attempt finished (no longer open).
func TestAuthoringService_Delete_BlockedByClosedAttempts(t *testing.T) {
	const testID = "cccccccc-0000-0000-0000-000000000003"
	categories := repomocks.NewMockExamCategoryRepository(t)
	repo := repomocks.NewMockExamTestRepository(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	repo.On("GetByID", mock.Anything, testID, false).Return(&models.ExamTestCatalog{
		ExamTest: models.ExamTest{ID: testID, CategoryID: authoringCategoryID, Category: toeicCategory()},
	}, nil)
	repo.On("CountOpenAttempts", mock.Anything, testID).Return(int64(0), nil)
	attempts.On("CountByExamTest", mock.Anything, testID).Return(int64(1), nil)
	svc := services.NewAuthoringService(categories, repo, attempts)

	err := svc.Delete(context.Background(), testID)
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "exam test is in use and cannot be deleted")
	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}
