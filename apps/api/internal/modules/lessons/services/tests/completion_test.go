package tests

import (
	"context"
	"encoding/json"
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

func TestReadingPartialStaysOpen(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	activity := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeReading,
		Config: datatypes.JSON(`{"text":"t","questions":[` +
			`{"stem":"s0","instruction":"i","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}],"answerKey":"A","explanation":"e0"},` +
			`{"stem":"s1","instruction":"i","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}],"answerKey":"B","explanation":"e1"}]}`),
	}
	attempt := &models.Attempt{
		ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress, Result: datatypes.JSON(`{}`),
	}
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	states := mocks.NewMockAttemptActivityStateRepository(t)
	repo.EXPECT().GetByID(mock.Anything, activityID).Return(activity, nil).Once()
	attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt, nil).Once()
	repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return([]*models.LessonActivity{activity}, nil).Once()
	var saved *models.Attempt
	attempts.EXPECT().Update(mock.Anything, mock.Anything).
		Run(func(_ context.Context, m *models.Attempt) { saved = m }).Return(nil).Once()

	svc := services.NewLessonActivityService(
		repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
		llmmocks.NewMockLLMClient(t), attempts, states, mocks.NewMockLessonRepository(t),
	)
	_, err := svc.CheckAnswer(context.Background(), userID, activityID, attemptID, 0, "A")
	require.NoError(t, err)
	require.NotNil(t, saved)
	var parts map[string]services.PartEntry
	require.NoError(t, json.Unmarshal(saved.Result, &parts))
	assert.Equal(t, services.PartStatusInProgress, parts[activityID].Status)
	assert.Equal(t, 50.0, parts[activityID].Score) // 1 correct of 2 total
	assert.Equal(t, enums.AttemptStatusInProgress, saved.Status)
}

func TestReadingFinalQuestionCompletesPart(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	activity := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeReading,
		Config: datatypes.JSON(`{"text":"t","questions":[` +
			`{"stem":"s0","instruction":"i","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}],"answerKey":"A","explanation":"e0"},` +
			`{"stem":"s1","instruction":"i","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}],"answerKey":"B","explanation":"e1"}]}`),
	}
	attempt := &models.Attempt{
		ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress,
		Result: datatypes.JSON(`{"` + activityID + `":{"type":"reading","status":"in_progress","score":50,"detail":{"outcomes":[{"index":0,"key":"A","correct":true}]}}}`),
	}
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	states := mocks.NewMockAttemptActivityStateRepository(t)
	repo.EXPECT().GetByID(mock.Anything, activityID).Return(activity, nil).Once()
	attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt, nil).Once()
	repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return([]*models.LessonActivity{activity}, nil).Once()
	var saved *models.Attempt
	attempts.EXPECT().Update(mock.Anything, mock.Anything).
		Run(func(_ context.Context, m *models.Attempt) { saved = m }).Return(nil).Once()
	states.EXPECT().DeleteByAttempt(mock.Anything, attemptID).Return(nil).Once()

	svc := services.NewLessonActivityService(
		repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
		llmmocks.NewMockLLMClient(t), attempts, states, mocks.NewMockLessonRepository(t),
	)
	_, err := svc.CheckAnswer(context.Background(), userID, activityID, attemptID, 1, "B")
	require.NoError(t, err)
	require.NotNil(t, saved)
	var parts map[string]services.PartEntry
	require.NoError(t, json.Unmarshal(saved.Result, &parts))
	assert.Equal(t, services.PartStatusScored, parts[activityID].Status)
	assert.Equal(t, 100.0, parts[activityID].Score)
	assert.Equal(t, enums.AttemptStatusCompleted, saved.Status)
}

type fixedSpeakingScorer struct{ score float64 }

func (f fixedSpeakingScorer) Score(context.Context, string, []byte, string) (*pronunciation.Result, error) {
	return &pronunciation.Result{Score: f.score}, nil
}

func TestSpeakingPartialUsesTotalItems(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	activity := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeSpeaking,
		Config: datatypes.JSON(`{"items":[` +
			`{"text":"one","modelAudioKey":"k0","modelVoice":"v"},` +
			`{"text":"two","modelAudioKey":"k1","modelVoice":"v"},` +
			`{"text":"three","modelAudioKey":"k2","modelVoice":"v"}]}`),
	}
	attempt := &models.Attempt{
		ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress, Result: datatypes.JSON(`{}`),
	}
	repo := mocks.NewMockLessonActivityRepository(t)
	attempts := mocks.NewMockAttemptRepository(t)
	states := mocks.NewMockAttemptActivityStateRepository(t)
	repo.EXPECT().GetByID(mock.Anything, activityID).Return(activity, nil).Once()
	attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt, nil).Once()
	repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return([]*models.LessonActivity{activity}, nil).Once()
	var saved *models.Attempt
	attempts.EXPECT().Update(mock.Anything, mock.Anything).
		Run(func(_ context.Context, m *models.Attempt) { saved = m }).Return(nil).Once()

	svc := services.NewLessonActivityService(
		repo, fixedSpeakingScorer{score: 90},
		llmmocks.NewMockLLMClient(t), attempts, states, mocks.NewMockLessonRepository(t),
	)
	_, err := svc.Pronounce(context.Background(), userID, activityID, attemptID, 0, []byte("audio"), "audio/webm")
	require.NoError(t, err)
	require.NotNil(t, saved)
	var parts map[string]services.PartEntry
	require.NoError(t, json.Unmarshal(saved.Result, &parts))
	assert.Equal(t, services.PartStatusInProgress, parts[activityID].Status)
	assert.Equal(t, 30.0, parts[activityID].Score) // 90 / 3 total items
}
