package tests

import (
	"engflex-api/internal/common"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/videos/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func setup(t *testing.T) (services.VideoCategoryService, *mocks.MockVideoCategoryRepository, *mocks.MockVideoExerciseRepository) {
	mockRepo := mocks.NewMockVideoCategoryRepository(t)
	exercisesMock := mocks.NewMockVideoExerciseRepository(t)
	svc := services.NewVideoCategoryService(mockRepo, exercisesMock)
	return svc, mockRepo, exercisesMock
}
func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}
