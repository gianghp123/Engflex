package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/modules/lessons/services"
)

func setupLesson(t *testing.T) (services.LessonService, *mocks.MockLessonSectionRepository, *mocks.MockLessonRepository, *mocks.MockAttemptRepository) {
	t.Helper()
	secMock := mocks.NewMockLessonSectionRepository(t)
	lessonMock := mocks.NewMockLessonRepository(t)
	attemptsMock := mocks.NewMockAttemptRepository(t)
	svc := services.NewLessonService(secMock, lessonMock, attemptsMock, mocks.NewMockLessonActivityRepository(t))
	return svc, secMock, lessonMock, attemptsMock
}

func TestLessonService_ListSections_ForwardsPublishStatus(t *testing.T) {
	svc, sections, _, _ := setupLesson(t)
	want := repositories.LessonUnitFilter{
		Level: enums.CEFRB1, Search: "web", Skill: enums.ActivityTypeReading,
		PublishStatus: enums.PublishStatusDraft,
	}
	sections.On("ListWithUnits", mock.Anything, want, true).
		Return([]*models.LessonSection{}, nil).Once()

	_, err := svc.ListSections(context.Background(), "admin_1", requests.ListLessons{
		ListParams:    common.ListParams{Search: " web "},
		Level:         enums.CEFRB1,
		Skill:         enums.ActivityTypeReading,
		PublishStatus: enums.PublishStatusDraft,
	}, true)
	require.NoError(t, err)
}

func TestLessonService_ListSections_LearnerIgnoresPublishStatus(t *testing.T) {
	svc, sections, _, _ := setupLesson(t)
	want := repositories.LessonUnitFilter{}
	sections.On("ListWithUnits", mock.Anything, want, false).
		Return([]*models.LessonSection{}, nil).Once()

	_, err := svc.ListSections(context.Background(), "user_1", requests.ListLessons{
		PublishStatus: enums.PublishStatusDraft,
	}, false)
	require.NoError(t, err)
}

func requireAppError(t *testing.T, err error, expectedStatus int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, expectedStatus, appErr.Status)
	return appErr
}
