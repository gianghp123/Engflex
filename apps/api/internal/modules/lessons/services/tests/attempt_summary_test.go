package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func TestGetAttemptSummary(t *testing.T) {
	const (
		userID      = "user-1"
		lessonID    = "11111111-1111-1111-1111-111111111111"
		otherLesson = "22222222-2222-2222-2222-222222222222"
		attemptID   = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		activityID  = "33333333-3333-3333-3333-333333333333"
	)
	score := 87.5
	base := func() *models.Attempt {
		return &models.Attempt{
			ID: attemptID, UserID: userID, LessonID: &[]string{lessonID}[0],
			Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusCompleted,
			Score:  &score,
			Result: []byte(`{"` + activityID + `":{"type":"reading","status":"scored","score":100,"detail":{}}}`),
		}
	}
	activities := []*models.LessonActivity{
		{ID: activityID, PartNumber: 1, Type: enums.ActivityTypeReading, Title: "Read"},
	}
	tests := []struct {
		name       string
		mutate     func(*models.Attempt)
		getErr     error
		wantStatus int
	}{
		{name: "owner", mutate: func(*models.Attempt) {}},
		{name: "foreign user", mutate: func(m *models.Attempt) { m.UserID = "other" }, wantStatus: http.StatusNotFound},
		{name: "wrong lesson", mutate: func(m *models.Attempt) { m.LessonID = &[]string{otherLesson}[0] }, wantStatus: http.StatusNotFound},
		{name: "wrong type", mutate: func(m *models.Attempt) { m.Type = enums.AttemptTypeExam }, wantStatus: http.StatusNotFound},
		{name: "not found", getErr: gorm.ErrRecordNotFound, wantStatus: http.StatusNotFound},
		{name: "repo error", getErr: gorm.ErrInvalidDB, wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := base()
			if tt.mutate != nil {
				tt.mutate(fixture)
			}
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			states := newStateRepo(t)
			attempts.EXPECT().GetByID(mock.Anything, attemptID).Return(fixture, tt.getErr).Once()
			if tt.wantStatus == 0 {
				repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return(activities, nil).Once()
			}
			svc := services.NewLessonActivityService(
				repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
				llmmocks.NewMockLLMClient(t), attempts, states, mocks.NewMockLessonRepository(t),
			)
			got, err := svc.GetAttemptSummary(context.Background(), userID, lessonID, attemptID)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, attemptID, got.AttemptID)
			assert.Equal(t, enums.AttemptStatusCompleted, got.Status)
			require.Len(t, got.Parts, 1)
			assert.Equal(t, activityID, got.Parts[0].ActivityID)
			assert.Equal(t, 100.0, got.Parts[0].Score)
		})
	}
}
