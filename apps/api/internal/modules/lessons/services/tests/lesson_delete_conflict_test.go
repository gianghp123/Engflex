package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// A soft delete (UPDATE deleted_at) never trips the attempts FK's RESTRICT,
// so the repository-level FK path is defense in depth only — the real
// guard is the attempts-count precheck below. This test pins that defense
// in depth still maps 23503 to 409, same message as before.
func TestLessonService_DeleteMapsFKToConflict(t *testing.T) {
	svc, _, lessonMock, attemptsMock, _, _, _ := setupLesson(t)
	attemptsMock.On("CountByLesson", mock.Anything, "lesson-1").Return(int64(0), nil).Once()
	lessonMock.On("Delete", mock.Anything, "lesson-1").Return(&pgconn.PgError{Code: "23503"}).Once()

	err := svc.Delete(context.Background(), "lesson-1")
	appErr := requireAppError(t, err, 409)
	assert.Equal(t, "lesson is in use and cannot be deleted", appErr.Message)
	require.NotNil(t, appErr)
}

// The real guard (B4): once Delete becomes a soft delete, the attempts
// precheck is what blocks deleting a lesson someone has already attempted —
// the DB's RESTRICT never fires on an UPDATE.
func TestLessonService_Delete_BlockedByAttempts(t *testing.T) {
	svc, _, lessonMock, attemptsMock, _, _, _ := setupLesson(t)
	attemptsMock.On("CountByLesson", mock.Anything, "lesson-1").Return(int64(1), nil).Once()

	err := svc.Delete(context.Background(), "lesson-1")
	appErr := requireAppError(t, err, 409)
	assert.Equal(t, "lesson is in use and cannot be deleted", appErr.Message)
	lessonMock.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}
