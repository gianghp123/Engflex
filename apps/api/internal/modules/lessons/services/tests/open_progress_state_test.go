package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func TestGetOpenProgressState(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
		writingID  = "44444444-4444-4444-4444-444444444444"
	)
	activity := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, PartNumber: 2, Type: enums.ActivityTypeSpeaking,
		Config: datatypes.JSON(`{"items":[{"text":"hi","modelAudioKey":"k","modelVoice":"v"}]}`),
	}
	attempt := &models.Attempt{
		ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress,
		CurrentActivityID: &[]string{activityID}[0],
		Result: datatypes.JSON(`{"` + activityID + `":{"type":"speaking","status":"scored","score":80,` +
			`"detail":{"items":{"0":{"score":80,"per":0.1,"wer":0.1,"errors":[],"totalErrors":0,` +
			`"engineVersion":"v","referenceHash":"h","result":{"score":80,"transcription":"hi","errors":[],"totalErrors":0}}}}}}`),
	}
	stateRows := []*models.AttemptActivityState{
		{AttemptID: attemptID, ActivityID: writingID, State: datatypes.JSON(`{"draft":"hello"}`)},
	}
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	states := mocks.NewMockAttemptActivityStateRepository(t)
	attempts.EXPECT().GetOpenAttempt(mock.Anything, userID, lessonID).Return(attempt, nil).Once()
	states.EXPECT().ListByAttempt(mock.Anything, attemptID).Return(stateRows, nil).Once()
	repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return([]*models.LessonActivity{activity}, nil).Once()
	svc := services.NewLessonActivityService(
		repo,
		pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
		llmmocks.NewMockLLMClient(t),
		attempts,
		states,
		mocks.NewMockLessonRepository(t),
	)

	got, err := svc.GetOpenProgress(context.Background(), userID, lessonID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, activityID, got.CurrentActivityID)
	assert.Equal(t, 2, got.CurrentPartNumber)
	assert.Equal(t, "hello", *got.ActivityStates[writingID].Draft)
	require.Len(t, got.Speaking[activityID].Items, 1)
	assert.Equal(t, 0, got.Speaking[activityID].Items[0].Index)
	assert.Equal(t, 80.0, got.Speaking[activityID].Items[0].Result.Score)
	assert.Contains(t, got.CompletedParts, activityID)
}
