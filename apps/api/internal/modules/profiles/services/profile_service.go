// Package services holds the profiles-domain business logic.
package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/profiles/dtos/requests"
)

// ProfileService owns the user profile, onboarding completion, and the
// central per-user app settings row (review caps today; more settings later).
type ProfileService struct {
	profiles repositories.UserProfileRepository
	settings repositories.UserSettingsRepository
}

// NewProfileService takes interfaces, never concretes.
func NewProfileService(profiles repositories.UserProfileRepository, settings repositories.UserSettingsRepository) *ProfileService {
	return &ProfileService{profiles: profiles, settings: settings}
}

// GetProfile returns the caller's profile, or a 404 AppError when absent.
func (s *ProfileService) GetProfile(ctx context.Context, userID string) (*models.UserProfile, error) {
	p, err := s.profiles.GetByUserID(ctx, userID)
	if err != nil {
		appErr := common.FromDBError(err, "profile")
		logger.Report(ctx, "profile read failed", appErr, "userID", userID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "profile read", "userID", userID)
	return p, nil
}

// CompleteOnboarding upserts the profile and marks onboarding done. The
// completion timestamp is set once and never reset, so re-submits and later
// profile edits are idempotent.
func (s *ProfileService) CompleteOnboarding(ctx context.Context, userID string, req requests.UpdateProfile) (*models.UserProfile, error) {
	p, err := s.profiles.GetByUserID(ctx, userID)
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		p = &models.UserProfile{UserID: userID}
	case err != nil:
		appErr := common.FromDBError(err, "profile")
		logger.Report(ctx, "profile load failed", appErr, "userID", userID)
		return nil, appErr
	}

	// Partial update: only provided fields overwrite (zero value = absent).
	if req.Level != "" {
		p.Preferences.Level = req.Level
	}
	if len(req.Goals) > 0 {
		p.Preferences.Goals = req.Goals
	}
	if req.DailyCommitmentMin != 0 {
		p.Preferences.DailyCommitmentMin = req.DailyCommitmentMin
	}
	if len(req.Topics) > 0 {
		p.Preferences.Topics = req.Topics
	}

	now := time.Now().UTC()
	if p.OnboardingCompletedAt == nil {
		p.OnboardingCompletedAt = &now
	}
	p.UpdatedAt = now

	if err := s.profiles.Upsert(ctx, p); err != nil {
		appErr := common.FromDBError(err, "profile")
		logger.Report(ctx, "profile upsert failed", appErr, "userID", userID)
		return nil, appErr
	}

	slog.InfoContext(ctx, "profile onboarding completed", "userID", userID)
	return p, nil
}

// GetUserSettings answers the central settings row; a missing row reads as
// the defaults (20 new words / 100 reviews a day). The vocabulary review
// loop reads the same row for its caps, so both surfaces never disagree.
func (s *ProfileService) GetUserSettings(ctx context.Context, userID string) (*models.UserSettings, error) {
	got, err := s.settings.Get(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &models.UserSettings{
			UserID:           userID,
			NewPerDay:        common.DefaultNewPerDay,
			ReviewsPerDay:    common.DefaultReviewsPerDay,
			RequestRetention: common.DefaultRequestRetention,
			MaximumInterval:  common.DefaultMaximumInterval,
		}, nil
	}
	if err != nil {
		appErr := common.FromDBError(err, "user settings")
		logger.Report(ctx, "user settings read failed", appErr, "userID", userID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "user settings read", "userID", userID)
	return got, nil
}

// UpdateUserSettings upserts the central settings row. The binding tags on
// requests.UpdateUserSettings already bound the CHECK bounds; re-checking
// against the common constants keeps the service honest for non-HTTP callers.
func (s *ProfileService) UpdateUserSettings(ctx context.Context, userID string, req requests.UpdateUserSettings) (*models.UserSettings, error) {
	if req.NewPerDay < common.MinNewPerDay || req.NewPerDay > common.MaxNewPerDay ||
		req.ReviewsPerDay < common.MinReviewsPerDay || req.ReviewsPerDay > common.MaxReviewsPerDay ||
		req.RequestRetention < common.MinRequestRetention || req.RequestRetention > common.MaxRequestRetention ||
		req.MaximumInterval < common.MinMaximumInterval || req.MaximumInterval > common.MaxMaximumInterval {
		// Pure validation 4xx stays silent (file precedent).
		return nil, common.UnprocessableEntity("settings out of bounds")
	}
	got, err := s.settings.Get(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		got = &models.UserSettings{UserID: userID}
	} else if err != nil {
		appErr := common.FromDBError(err, "user settings")
		logger.Report(ctx, "user settings load failed", appErr, "userID", userID)
		return nil, appErr
	}
	got.NewPerDay = req.NewPerDay
	got.ReviewsPerDay = req.ReviewsPerDay
	got.RequestRetention = req.RequestRetention
	got.MaximumInterval = req.MaximumInterval
	got.UpdatedAt = time.Now().UTC()
	if err := s.settings.Upsert(ctx, got); err != nil {
		appErr := common.FromDBError(err, "user settings")
		logger.Report(ctx, "user settings upsert failed", appErr, "userID", userID)
		return nil, appErr
	}
	slog.InfoContext(ctx, "user settings updated", "userID", userID,
		"newPerDay", got.NewPerDay, "reviewsPerDay", got.ReviewsPerDay,
		"requestRetention", got.RequestRetention, "maximumInterval", got.MaximumInterval)
	return got, nil
}
