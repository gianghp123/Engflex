package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/lessons/dtos/responses"
	"engflex-api/internal/modules/lessons/services"
	voicemocks "engflex-api/internal/voice/mocks"
	"engflex-api/internal/voice/pronunciation"
)

func TestGetLatestSummary(t *testing.T) {
	const (
		userID   = "user-1"
		lessonID = "11111111-1111-1111-1111-111111111111"
		actRead  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		actWrite = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	)
	score := 87.5
	now := time.Now().UTC()
	completed := &models.Attempt{
		ID:          "cccccccc-cccc-cccc-cccc-cccccccccccc",
		UserID:      userID,
		LessonID:    &[]string{lessonID}[0],
		Type:        enums.AttemptTypeLesson,
		Status:      enums.AttemptStatusCompleted,
		Score:       &score,
		CreatedAt:   now,
		SubmittedAt: &now,
		Result: []byte(`{` +
			`"` + actWrite + `":{"type":"writing","score":75,"detail":{}},` +
			`"` + actRead + `":{"type":"reading","score":100,"detail":{}}` +
			`}`),
	}
	activities := []*models.LessonActivity{
		{ID: actWrite, PartNumber: 2, Type: enums.ActivityTypeWriting, Title: "Write a memo"},
		{ID: actRead, PartNumber: 1, Type: enums.ActivityTypeReading, Title: "Read a brief"},
	}

	tests := []struct {
		name       string
		lessonID   string
		setup      func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository)
		wantStatus int
		want       *responses.LessonRunSummary
	}{
		{
			name: "parts follow lesson order and keep stored scores",
			setup: func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository) {
				attempts.EXPECT().GetLatestCompletedLessonAttempt(mock.Anything, userID, lessonID).
					Return(completed, nil).Once()
				repo.EXPECT().ListByLesson(mock.Anything, lessonID).Return(activities, nil).Once()
			},
			want: &responses.LessonRunSummary{
				AttemptID:   completed.ID,
				Status:      enums.AttemptStatusCompleted,
				Score:       &score,
				CreatedAt:   now,
				CompletedAt: &now,
				Parts: []responses.LessonPartSummary{
					{
						ActivityID: actRead,
						PartNumber: 1,
						Type:       enums.ActivityTypeReading,
						Title:      "Read a brief",
						Score:      100,
						Status:     services.PartStatusScored,
					},
					{
						ActivityID: actWrite,
						PartNumber: 2,
						Type:       enums.ActivityTypeWriting,
						Title:      "Write a memo",
						Score:      75,
						Status:     services.PartStatusScored,
					},
				},
			},
		},
		{
			name: "no completed run maps to 404",
			setup: func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository) {
				attempts.EXPECT().GetLatestCompletedLessonAttempt(mock.Anything, userID, lessonID).
					Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "malformed lesson id is 400",
			lessonID:   "not-a-uuid",
			setup:      func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository) {},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "attempt lookup failure is a hidden 500",
			setup: func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository) {
				attempts.EXPECT().GetLatestCompletedLessonAttempt(mock.Anything, userID, lessonID).
					Return(nil, gorm.ErrInvalidDB).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "activity lookup failure is a hidden 500",
			setup: func(attempts *mocks.MockAttemptRepository, repo *mocks.MockLessonActivityRepository) {
				attempts.EXPECT().GetLatestCompletedLessonAttempt(mock.Anything, userID, lessonID).
					Return(completed, nil).Once()
				repo.EXPECT().ListByLesson(mock.Anything, lessonID).
					Return(nil, gorm.ErrInvalidDB).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockLessonActivityRepository(t)
			attempts := mocks.NewMockAttemptRepository(t)
			tt.setup(attempts, repo)
			svc := services.NewLessonActivityService(
				repo,
				pronunciation.NewScorer(voicemocks.NewMockPronounceEngine(t)),
				llmmocks.NewMockLLMClient(t),
				attempts,
				newStateRepo(t),
				mocks.NewMockLessonRepository(t),
			)
			lesson := lessonID
			if tt.lessonID != "" {
				lesson = tt.lessonID
			}
			got, err := svc.GetLatestSummary(context.Background(), userID, lesson)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
