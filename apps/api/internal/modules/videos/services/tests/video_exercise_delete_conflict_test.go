package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// A soft delete never trips the attempts FK's RESTRICT, so the repository
// path is defense in depth only — the real guard is the attempts-count
// precheck below. This pins that defense in depth still maps 23503 to 409.
func TestVideoExerciseService_DeleteMapsFKToConflict(t *testing.T) {
	svc, mockRepo, _, _, _, attemptsMock := setupExercise(t)
	attemptsMock.On("CountByVideoExercise", mock.Anything, "exercise-1").Return(int64(0), nil).Once()
	mockRepo.On("Delete", mock.Anything, "exercise-1").Return(&pgconn.PgError{Code: "23503"}).Once()

	err := svc.Delete(context.Background(), "exercise-1")
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "video exercise is in use and cannot be deleted")
}

// The real guard (B6): once Delete becomes a soft delete, the attempts
// precheck is what blocks deleting a video someone has already attempted.
func TestVideoExerciseService_Delete_BlockedByAttempts(t *testing.T) {
	svc, mockRepo, _, _, _, attemptsMock := setupExercise(t)
	attemptsMock.On("CountByVideoExercise", mock.Anything, "exercise-1").Return(int64(1), nil).Once()

	err := svc.Delete(context.Background(), "exercise-1")
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "video exercise is in use and cannot be deleted")
	mockRepo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}
