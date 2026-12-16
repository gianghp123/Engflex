package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/dtos/requests"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func TestLessonService_ListSections_RepoError(t *testing.T) {
	svc, secMock, _, _, _, _, _ := setupLesson(t)
	secMock.On("ListWithUnits", mock.Anything, mock.Anything, mock.Anything).
		Return(nil, assert.AnError)

	res, err := svc.ListSections(context.Background(), "user_1", requests.ListLessons{}, false)

	requireAppError(t, err, http.StatusInternalServerError)
	assert.Nil(t, res)
}

func TestLessonActivityService_ListByLesson_EmptyReturns200(t *testing.T) {
	lessonID := "11111111-1111-1111-1111-111111111111"
	repo := mocks.NewMockLessonActivityRepository(t)
	repo.On("ListByLesson", mock.Anything, lessonID).
		Return(make([]*models.LessonActivity, 0), nil)
	svc := services.NewLessonActivityService(repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)), llmmocks.NewMockLLMClient(t), mocks.NewMockAttemptRepository(t), newStateRepo(t), mocks.NewMockLessonRepository(t))

	res, err := svc.ListByLesson(context.Background(), lessonID)

	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Empty(t, res)
}
