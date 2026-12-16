package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func newLessonActivityServiceForDelete(t *testing.T, repo *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository) services.LessonActivityService {
	t.Helper()
	return services.NewLessonActivityService(
		repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
		llmmocks.NewMockLLMClient(t), attempts, newStateRepo(t), mocks.NewMockLessonRepository(t),
	)
}

// B8: an activity still inside an in-progress attempt's frozen part set
// must not be deletable — that run's saved progress on this part would be
// destroyed with no way back.
func TestLessonActivityService_Delete_BlockedByInProgressAttempt(t *testing.T) {
	const activityID = "33333333-3333-3333-3333-333333333333"
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	attempts.EXPECT().CountInProgressByActivity(mock.Anything, activityID).Return(int64(1), nil).Once()
	svc := newLessonActivityServiceForDelete(t, repo, attempts)

	err := svc.Delete(context.Background(), activityID)

	requireAppError(t, err, http.StatusConflict)
	repo.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}

// The activity deletes normally once nobody has it open.
func TestLessonActivityService_Delete_ProceedsWhenNobodyIsMidRun(t *testing.T) {
	const activityID = "33333333-3333-3333-3333-333333333333"
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	attempts.EXPECT().CountInProgressByActivity(mock.Anything, activityID).Return(int64(0), nil).Once()
	repo.EXPECT().Delete(mock.Anything, activityID).Return(nil).Once()
	svc := newLessonActivityServiceForDelete(t, repo, attempts)

	require.NoError(t, svc.Delete(context.Background(), activityID))
}
