package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func stateService(t *testing.T, repo *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository, states *mocks.MockAttemptActivityStateRepository) services.LessonActivityService {
	t.Helper()
	return services.NewLessonActivityService(
		repo,
		pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
		llmmocks.NewMockLLMClient(t),
		attempts,
		states,
		mocks.NewMockLessonRepository(t),
	)
}

func TestSaveCurrentActivity(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	activity := &models.LessonActivity{ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeReading}
	attempt := func(status enums.AttemptStatus) *models.Attempt {
		return &models.Attempt{
			ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
			Type: enums.AttemptTypeLesson, Status: status, Result: datatypes.JSON(`{}`),
		}
	}

	tests := []struct {
		name       string
		lessonID   string
		attemptID  string
		setup      func(*mocks.MockLessonActivityRepository, *mocks.MockAttemptRepository, *mocks.MockAttemptActivityStateRepository)
		wantStatus int
	}{
		{
			name: "saves the current activity",
			setup: func(repo *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository, _ *mocks.MockAttemptActivityStateRepository) {
				attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt(enums.AttemptStatusInProgress), nil).Once()
				repo.EXPECT().GetByID(mock.Anything, activityID).Return(activity, nil).Once()
				attempts.EXPECT().SetCurrentActivity(mock.Anything, attemptID, activityID).Return(nil).Once()
			},
		},
		{
			name:      "malformed lesson id",
			lessonID:  "nope",
			attemptID: attemptID,
			setup: func(*mocks.MockLessonActivityRepository, *mocks.MockAttemptRepository, *mocks.MockAttemptActivityStateRepository) {
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:      "closed attempt",
			lessonID:  lessonID,
			attemptID: attemptID,
			setup: func(repo *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository, _ *mocks.MockAttemptActivityStateRepository) {
				attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt(enums.AttemptStatusCompleted), nil).Once()
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:      "activity belongs to another lesson",
			lessonID:  lessonID,
			attemptID: attemptID,
			setup: func(repo *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository, _ *mocks.MockAttemptActivityStateRepository) {
				attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt(enums.AttemptStatusInProgress), nil).Once()
				repo.EXPECT().GetByID(mock.Anything, activityID).Return(&models.LessonActivity{ID: activityID, LessonID: "other"}, nil).Once()
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:      "attempt lookup fails",
			lessonID:  lessonID,
			attemptID: attemptID,
			setup: func(_ *mocks.MockLessonActivityRepository, attempts *mocks.MockAttemptRepository, _ *mocks.MockAttemptActivityStateRepository) {
				attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			states := mocks.NewMockAttemptActivityStateRepository(t)
			tt.setup(repo, attempts, states)
			svc := stateService(t, repo, attempts, states)
			lesson := tt.lessonID
			if lesson == "" {
				lesson = lessonID
			}
			attempt := tt.attemptID
			if attempt == "" {
				attempt = attemptID
			}
			err := svc.SaveCurrentActivity(context.Background(), userID, lesson, attempt, activityID)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestSaveActivityStateValidatesByType(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	attempt := &models.Attempt{
		ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress, Result: datatypes.JSON(`{}`),
	}
	reading := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeReading,
		Config: datatypes.JSON(`{"text":"t","questions":[{"stem":"s","instruction":"i","options":[{"key":"A","text":"a"},{"key":"B","text":"b"}],"answerKey":"A","explanation":"e"}]}`),
	}
	speaking := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeSpeaking,
		Config: datatypes.JSON(`{"items":[{"text":"hi","modelAudioKey":"k","modelVoice":"v"}]}`),
	}
	writing := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeWriting,
		Config: datatypes.JSON(`{"task":"email","instructions":"i","stimulus":"s","minWords":1,"maxWords":20,"modelAnswer":"m","checklist":[]}`),
	}

	tests := []struct {
		name       string
		activity   *models.LessonActivity
		state      string
		wantStatus int
	}{
		{name: "reading selection", activity: reading, state: `{"questionIndex":0,"answers":{"0":"B"}}`},
		{name: "reading bad index", activity: reading, state: `{"questionIndex":2}`, wantStatus: http.StatusBadRequest},
		{name: "reading bad option", activity: reading, state: `{"answers":{"0":"Z"}}`, wantStatus: http.StatusBadRequest},
		{name: "writing draft", activity: writing, state: `{"draft":"hello"}`},
		{name: "writing empty draft", activity: writing, state: `{"draft":""}`},
		{name: "speaking item", activity: speaking, state: `{"itemIndex":0}`},
		{name: "speaking bad item", activity: speaking, state: `{"itemIndex":1}`, wantStatus: http.StatusBadRequest},
		{name: "unknown field", activity: writing, state: `{"bogus":true}`, wantStatus: http.StatusBadRequest},
		{name: "malformed json", activity: writing, state: `{`, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			states := mocks.NewMockAttemptActivityStateRepository(t)
			repo.EXPECT().GetByID(mock.Anything, activityID).Return(tt.activity, nil).Once()
			attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(attempt, nil).Once()
			if tt.wantStatus == 0 {
				states.EXPECT().Upsert(mock.Anything, mock.Anything).Return(nil).Once()
			}
			svc := stateService(t, repo, attempts, states)
			err := svc.SaveActivityState(context.Background(), userID, activityID, attemptID, []byte(tt.state))
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				states.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestSaveActivityStateOwnershipAndClosed(t *testing.T) {
	const (
		userID     = "user-1"
		lessonID   = "11111111-1111-1111-1111-111111111111"
		attemptID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID = "33333333-3333-3333-3333-333333333333"
	)
	writing := &models.LessonActivity{
		ID: activityID, LessonID: lessonID, Type: enums.ActivityTypeWriting,
		Config: datatypes.JSON(`{"task":"email","instructions":"i","stimulus":"s","minWords":1,"maxWords":20,"modelAnswer":"m","checklist":[]}`),
	}
	openFor := func(user string, status enums.AttemptStatus) *models.Attempt {
		return &models.Attempt{
			ID: attemptID, UserID: user, LessonID: &[]string{lessonID}[0],
			Type: enums.AttemptTypeLesson, Status: status, Result: datatypes.JSON(`{}`),
		}
	}

	tests := []struct {
		name       string
		attempt    *models.Attempt
		wantStatus int
	}{
		{name: "foreign user", attempt: openFor("other", enums.AttemptStatusInProgress), wantStatus: http.StatusNotFound},
		{name: "completed attempt", attempt: openFor(userID, enums.AttemptStatusCompleted), wantStatus: http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			states := mocks.NewMockAttemptActivityStateRepository(t)
			repo.EXPECT().GetByID(mock.Anything, activityID).Return(writing, nil).Once()
			attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(tt.attempt, nil).Once()
			svc := stateService(t, repo, attempts, states)
			err := svc.SaveActivityState(context.Background(), userID, activityID, attemptID, []byte(`{"draft":"hi"}`))
			requireAppError(t, err, tt.wantStatus)
			states.AssertNotCalled(t, "Upsert", mock.Anything, mock.Anything)
		})
	}
}
