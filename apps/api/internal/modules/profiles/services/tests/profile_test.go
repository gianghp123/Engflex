package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/profiles/dtos/requests"
	"engflex-api/internal/modules/profiles/services"
)

const profileUserID = "user_profile_1"

func requireAppError(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, status, appErr.Status)
}

func TestCompleteOnboarding(t *testing.T) {
	completed := time.Date(2026, 5, 18, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		name            string
		existing        *models.UserProfile
		loadErr         error
		upsertErr       error
		req             requests.UpdateProfile
		wantErrStatus   int
		wantPreferences models.Preferences
	}{
		{
			name:    "new profile completes onboarding",
			loadErr: gorm.ErrRecordNotFound,
			req: requests.UpdateProfile{
				Level:              enums.LevelIntermediate,
				Goals:              []enums.Goal{enums.GoalWork, enums.GoalExams},
				DailyCommitmentMin: 15,
				Topics:             []enums.InterestTopic{enums.InterestTopicBusiness, enums.InterestTopicNews},
			},
			wantPreferences: models.Preferences{
				Level:              enums.LevelIntermediate,
				Goals:              []enums.Goal{enums.GoalWork, enums.GoalExams},
				DailyCommitmentMin: 15,
				Topics:             []enums.InterestTopic{enums.InterestTopicBusiness, enums.InterestTopicNews},
			},
		},
		{
			name: "partial body merges into existing preferences",
			existing: &models.UserProfile{UserID: profileUserID, Preferences: models.Preferences{
				Level:              enums.LevelBeginner,
				Goals:              []enums.Goal{enums.GoalTravel},
				DailyCommitmentMin: 30,
				Topics:             []enums.InterestTopic{enums.InterestTopicFood, enums.InterestTopicMusic},
			}},
			req: requests.UpdateProfile{Goals: []enums.Goal{enums.GoalWork}},
			wantPreferences: models.Preferences{
				Level:              enums.LevelBeginner,
				Goals:              []enums.Goal{enums.GoalWork},
				DailyCommitmentMin: 30,
				Topics:             []enums.InterestTopic{enums.InterestTopicFood, enums.InterestTopicMusic},
			},
		},
		{
			name:            "already-completed timestamp is not reset",
			existing:        &models.UserProfile{UserID: profileUserID, OnboardingCompletedAt: &completed},
			req:             requests.UpdateProfile{Level: enums.LevelAdvanced},
			wantPreferences: models.Preferences{Level: enums.LevelAdvanced},
		},
		{
			name:          "upsert error maps to 500",
			loadErr:       gorm.ErrRecordNotFound,
			upsertErr:     errors.New("boom"),
			req:           requests.UpdateProfile{Level: enums.LevelBeginner},
			wantErrStatus: http.StatusInternalServerError,
		},
		{
			name:          "load error maps to 500",
			loadErr:       errors.New("boom"),
			wantErrStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockUserProfileRepository(t)
			repo.On("GetByUserID", mock.Anything, profileUserID).Return(tt.existing, tt.loadErr)
			repo.On("Upsert", mock.Anything, mock.Anything).Return(tt.upsertErr).Maybe()

			svc := services.NewProfileService(repo, repomocks.NewMockUserSettingsRepository(t))
			got, err := svc.CompleteOnboarding(context.Background(), profileUserID, tt.req)

			if tt.wantErrStatus != 0 {
				requireAppError(t, err, tt.wantErrStatus)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tt.wantPreferences, got.Preferences)
			require.NotNil(t, got.OnboardingCompletedAt)
			if tt.name == "already-completed timestamp is not reset" {
				assert.Equal(t, completed, *got.OnboardingCompletedAt)
			}
		})
	}
}

func TestGetProfileNotFound(t *testing.T) {
	repo := repomocks.NewMockUserProfileRepository(t)
	repo.On("GetByUserID", mock.Anything, profileUserID).Return(nil, gorm.ErrRecordNotFound)

	svc := services.NewProfileService(repo, repomocks.NewMockUserSettingsRepository(t))
	got, err := svc.GetProfile(context.Background(), profileUserID)

	require.Nil(t, got)
	requireAppError(t, err, http.StatusNotFound)
}

func TestGetUserSettingsDefaults(t *testing.T) {
	tests := []struct {
		name     string
		stored   *models.UserSettings
		getErr   error
		wantErr  int
		wantNew  int
		wantRev  int
		wantRet  float64
		wantMaxI int
	}{
		{
			name:     "absent row answers every default, FSRS knobs included",
			getErr:   gorm.ErrRecordNotFound,
			wantNew:  common.DefaultNewPerDay,
			wantRev:  common.DefaultReviewsPerDay,
			wantRet:  common.DefaultRequestRetention,
			wantMaxI: common.DefaultMaximumInterval,
		},
		{
			name:     "stored row keeps the learner's FSRS knobs",
			stored:   &models.UserSettings{UserID: profileUserID, NewPerDay: 30, ReviewsPerDay: 200, RequestRetention: 0.85, MaximumInterval: 365},
			wantNew:  30,
			wantRev:  200,
			wantRet:  0.85,
			wantMaxI: 365,
		},
		{
			name:    "db failure maps to 500",
			getErr:  errors.New("boom"),
			wantErr: http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := repomocks.NewMockUserSettingsRepository(t)
			settings.EXPECT().Get(mock.Anything, profileUserID).Return(tt.stored, tt.getErr).Once()

			svc := services.NewProfileService(repomocks.NewMockUserProfileRepository(t), settings)
			got, err := svc.GetUserSettings(context.Background(), profileUserID)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantNew, got.NewPerDay)
			assert.Equal(t, tt.wantRev, got.ReviewsPerDay)
			assert.InDelta(t, tt.wantRet, got.RequestRetention, 0.0001)
			assert.Equal(t, tt.wantMaxI, got.MaximumInterval)
		})
	}
}

func TestUpdateUserSettings(t *testing.T) {
	valid := requests.UpdateUserSettings{
		NewPerDay: 20, ReviewsPerDay: 100, RequestRetention: 0.90, MaximumInterval: 36500,
	}

	tests := []struct {
		name      string
		req       requests.UpdateUserSettings
		loadErr   error
		upsertErr error
		wantErr   int
	}{
		{name: "valid settings upsert into a fresh row", req: valid, loadErr: gorm.ErrRecordNotFound},
		{
			name: "existing row merges the new FSRS knobs",
			req: requests.UpdateUserSettings{
				NewPerDay: 30, ReviewsPerDay: 200, RequestRetention: 0.85, MaximumInterval: 365,
			},
		},
		{
			name:    "retention below the floor is 422",
			req:     requests.UpdateUserSettings{NewPerDay: 20, ReviewsPerDay: 100, RequestRetention: 0.5, MaximumInterval: 36500},
			wantErr: http.StatusUnprocessableEntity,
		},
		{
			name:    "maximum interval above the ceiling is 422",
			req:     requests.UpdateUserSettings{NewPerDay: 20, ReviewsPerDay: 100, RequestRetention: 0.9, MaximumInterval: 40000},
			wantErr: http.StatusUnprocessableEntity,
		},
		{
			name:    "daily cap out of bounds is 422",
			req:     requests.UpdateUserSettings{NewPerDay: 1, ReviewsPerDay: 100, RequestRetention: 0.9, MaximumInterval: 36500},
			wantErr: http.StatusUnprocessableEntity,
		},
		{
			name:    "load failure maps to 500",
			req:     valid,
			loadErr: errors.New("boom"),
			wantErr: http.StatusInternalServerError,
		},
		{
			name:      "upsert failure maps to 500",
			req:       valid,
			loadErr:   gorm.ErrRecordNotFound,
			upsertErr: errors.New("boom"),
			wantErr:   http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := repomocks.NewMockUserSettingsRepository(t)
			if tt.wantErr == 0 || tt.wantErr == http.StatusInternalServerError {
				if tt.wantErr == 0 || tt.loadErr != nil {
					settings.EXPECT().Get(mock.Anything, profileUserID).
						Return(&models.UserSettings{UserID: profileUserID}, tt.loadErr).
						Maybe()
				}
			}
			if tt.wantErr == 0 || tt.upsertErr != nil {
				var saved *models.UserSettings
				settings.EXPECT().Upsert(mock.Anything, mock.Anything).
					Return(tt.upsertErr).Once().
					Run(func(args mock.Arguments) { saved = args[1].(*models.UserSettings) })
				defer func() {
					if tt.wantErr == 0 && saved != nil {
						assert.Equal(t, tt.req.NewPerDay, saved.NewPerDay)
						assert.Equal(t, tt.req.ReviewsPerDay, saved.ReviewsPerDay)
						assert.InDelta(t, tt.req.RequestRetention, saved.RequestRetention, 0.0001)
						assert.Equal(t, tt.req.MaximumInterval, saved.MaximumInterval)
					}
				}()
			}

			svc := services.NewProfileService(repomocks.NewMockUserProfileRepository(t), settings)
			got, err := svc.UpdateUserSettings(context.Background(), profileUserID, tt.req)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.req.NewPerDay, got.NewPerDay)
		})
	}
}
