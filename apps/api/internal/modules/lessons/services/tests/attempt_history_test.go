package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func TestGetAttemptHistory(t *testing.T) {
	const (
		userID   = "user-1"
		lessonID = "11111111-1111-1111-1111-111111111111"
		openID   = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		doneID   = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
		actID    = "33333333-3333-3333-3333-333333333333"
	)
	now := time.Now().UTC()
	open := &models.Attempt{
		ID: openID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusInProgress,
		CurrentActivityID: &[]string{actID}[0], CreatedAt: now,
		Result: []byte(`{"` + actID + `":{"type":"reading","status":"in_progress","score":50,"detail":{}}}`),
	}
	doneScore := 82.0
	done := &models.Attempt{
		ID: doneID, UserID: userID, LessonID: &[]string{lessonID}[0],
		Type: enums.AttemptTypeLesson, Status: enums.AttemptStatusCompleted,
		Score: &doneScore, CreatedAt: now.Add(-time.Hour), SubmittedAt: &now,
		Result: []byte(`{"` + actID + `":{"type":"reading","status":"scored","score":100,"detail":{}}}`),
	}
	activities := []*models.LessonActivity{
		{ID: actID, PartNumber: 1, Type: enums.ActivityTypeReading, Title: "Read"},
	}
	tests := []struct {
		name string
		rows []*models.Attempt
		want *responses.LessonAttemptHistory
	}{
		{
			name: "newest open plus completed",
			rows: []*models.Attempt{open, done},
			want: &responses.LessonAttemptHistory{
				Open: &responses.LessonAttemptRun{
					AttemptID: openID, Status: enums.AttemptStatusInProgress,
					CurrentActivityID: actID, CurrentPartNumber: 1,
					PartsCompleted: 0, PartsTotal: 1, CompletedActivityIDs: []string{},
					CreatedAt: now,
				},
				Completed: []responses.LessonAttemptRun{
					{AttemptID: doneID, Status: enums.AttemptStatusCompleted, Score: &doneScore,
						PartsCompleted: 1, PartsTotal: 1, CompletedActivityIDs: []string{actID},
						CreatedAt: now.Add(-time.Hour), CompletedAt: &now},
				},
			},
		},
		{
			name: "older open ignored when newest is completed",
			rows: []*models.Attempt{done, open},
			want: &responses.LessonAttemptHistory{
				Open: nil,
				Completed: []responses.LessonAttemptRun{
					{AttemptID: doneID, Status: enums.AttemptStatusCompleted, Score: &doneScore,
						PartsCompleted: 1, PartsTotal: 1, CompletedActivityIDs: []string{actID},
						CreatedAt: now.Add(-time.Hour), CompletedAt: &now},
				},
			},
		},
		{
			name: "no attempts",
			rows: []*models.Attempt{},
			want: &responses.LessonAttemptHistory{Completed: []responses.LessonAttemptRun{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			states := newStateRepo(t)
			attempts.EXPECT().ListLessonRuns(mock.Anything, userID, lessonID, 21).Return(tt.rows, nil).Once()
			repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return(activities, nil).Once()
			svc := services.NewLessonActivityService(
				repo, pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
				llmmocks.NewMockLLMClient(t), attempts, states, mocks.NewMockLessonRepository(t),
			)
			got, err := svc.GetAttemptHistory(context.Background(), userID, lessonID)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
