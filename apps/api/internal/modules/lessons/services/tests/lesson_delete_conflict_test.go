package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// Deleting a lesson referenced by attempts hits the RESTRICT FK (23503) and
// must surface 409 "in use", not 404 — the lesson exists, it is referenced.
func TestLessonService_DeleteMapsFKToConflict(t *testing.T) {
	svc, _, lessonMock, _ := setupLesson(t)
	lessonMock.On("Delete", mock.Anything, "lesson-1").Return(&pgconn.PgError{Code: "23503"}).Once()

	err := svc.Delete(context.Background(), "lesson-1")
	appErr := requireAppError(t, err, 409)
	assert.Equal(t, "lesson is in use; unpublish it instead", appErr.Message)
	require.NotNil(t, appErr)
}
