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

// Deleting an exam test referenced by attempts hits the RESTRICT FK (23503)
// and must surface 409 "in use", not 404 — the admin unpublishes instead.
func TestAuthoringService_DeleteMapsFKToConflict(t *testing.T) {
	const testID = "cccccccc-0000-0000-0000-000000000003"
	categories := repomocks.NewMockExamCategoryRepository(t)
	repo := repomocks.NewMockExamTestRepository(t)
	repo.On("GetByID", mock.Anything, testID, false).Return(&models.ExamTestCatalog{
		ExamTest: models.ExamTest{ID: testID, CategoryID: authoringCategoryID, Category: toeicCategory()},
	}, nil)
	repo.On("CountOpenAttempts", mock.Anything, testID).Return(int64(0), nil)
	repo.On("Delete", mock.Anything, testID).Return(&pgconn.PgError{Code: "23503"}).Once()
	svc := services.NewAuthoringService(categories, repo)

	err := svc.Delete(context.Background(), testID)
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "exam test is in use; unpublish it instead")
}
