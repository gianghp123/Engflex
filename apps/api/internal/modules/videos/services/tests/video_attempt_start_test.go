package tests

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/videos/dtos/requests"
	"engflex-api/internal/modules/videos/services"
)

func TestVideoAttemptService_StartAttempt_ResetBehaviour(t *testing.T) {
	videoID := "11111111-1111-1111-1111-111111111111"
	existingID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	userID := "user-1"
	easy := "easy"
	normal := "normal"

	tests := []struct {
		name      string
		reset     bool
		level     *string
		hasOpen   bool
		wantID    string
		wantLevel string
	}{
		{
			name:      "reuses existing open attempt when reset is false",
			reset:     false,
			level:     &normal,
			hasOpen:   true,
			wantID:    existingID,
			wantLevel: easy,
		},
		{
			name:      "abandons open attempt and starts fresh when reset is true",
			reset:     true,
			level:     &normal,
			hasOpen:   true,
			wantID:    "",
			wantLevel: normal,
		},
		{
			name:      "creates attempt when none open even if reset is true",
			reset:     true,
			level:     &easy,
			hasOpen:   false,
			wantID:    "",
			wantLevel: easy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempts := mocks.NewMockAttemptRepository(t)
			exercises := mocks.NewMockVideoExerciseRepository(t)
			transcripts := mocks.NewMockVideoTranscriptRepository(t)
			transactions := mocks.NewMockTransactionManager(t)

			transactions.EXPECT().Run(mock.Anything, mock.Anything).
				RunAndReturn(func(ctx context.Context, fn func(*gorm.DB) error) error {
					return fn(nil)
				}).Once()
			exercises.EXPECT().WithTx(mock.Anything).Return(exercises).Once()
			exercises.EXPECT().GetByIDForUpdate(mock.Anything, videoID).
				Return(&models.VideoExercise{ID: videoID}, nil).Once()
			attempts.EXPECT().WithTx(mock.Anything).Return(attempts).Once()

			var oldAttempt *models.Attempt
			if tt.hasOpen {
				oldPayload, err := json.Marshal(requests.SaveVideoProgress{Level: &easy, DictationVersion: 1})
				require.NoError(t, err)
				oldAttempt = &models.Attempt{
					ID: existingID, UserID: userID, VideoExerciseID: &videoID,
					Type: enums.AttemptTypeDictation, Status: enums.AttemptStatusInProgress,
					Result: oldPayload,
				}
				attempts.EXPECT().GetVideoAttempt(mock.Anything, userID, videoID, enums.AttemptTypeDictation).
					Return(oldAttempt, nil).Once()
				if tt.reset {
					attempts.EXPECT().Update(mock.Anything, oldAttempt).Return(nil).Once()
				}
			} else {
				attempts.EXPECT().GetVideoAttempt(mock.Anything, userID, videoID, enums.AttemptTypeDictation).
					Return(nil, gorm.ErrRecordNotFound).Once()
			}

			if !tt.hasOpen || tt.reset {
				attempts.EXPECT().Create(mock.Anything, mock.AnythingOfType("*models.Attempt")).Return(nil).Once()
			}

			svc := services.NewVideoAttemptService(attempts, exercises, transcripts, transactions, nil)
			got, err := svc.StartAttempt(context.Background(), userID, videoID, enums.AttemptTypeDictation, requests.StartVideoAttempt{
				Type:  enums.AttemptTypeDictation,
				Level: tt.level,
				Reset: tt.reset,
			}, false)
			require.NoError(t, err)
			require.NotNil(t, got)
			if tt.hasOpen && !tt.reset {
				assert.Equal(t, tt.wantID, got.ID)
			} else {
				assert.NotEqual(t, existingID, got.ID)
				if tt.hasOpen {
					assert.Equal(t, enums.AttemptStatusAbandoned, oldAttempt.Status)
				}
			}
			var payload requests.SaveVideoProgress
			require.NoError(t, json.Unmarshal(got.Result, &payload))
			require.NotNil(t, payload.Level)
			assert.Equal(t, tt.wantLevel, *payload.Level)
		})
	}
}
