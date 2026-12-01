package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Deleting a video exercise referenced by attempts hits the RESTRICT FK
// (23503) and must surface 409 "in use", not 404.
func TestVideoExerciseService_DeleteMapsFKToConflict(t *testing.T) {
	svc, mockRepo := setupExercise(t)
	mockRepo.On("Delete", mock.Anything, "exercise-1").Return(&pgconn.PgError{Code: "23503"}).Once()

	err := svc.Delete(context.Background(), "exercise-1")
	requireAppError(t, err, 409)
	assert.Contains(t, err.Error(), "video exercise is in use; unpublish it instead")
}
