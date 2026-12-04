package services

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/scenarios/dtos/requests"
)

type VoiceSettingsService struct {
	settings repositories.VoiceSettingRepository
}

func NewVoiceSettingsService(settings repositories.VoiceSettingRepository) *VoiceSettingsService {
	return &VoiceSettingsService{settings: settings}
}

// Get returns the singleton, or common.DefaultFreeTalkDurationMin when the
// row is absent.
func (s *VoiceSettingsService) Get(ctx context.Context) (*models.VoiceSetting, error) {
	m, err := s.settings.Get(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		m = &models.VoiceSetting{ID: true, FreeTalkMaxDurationMin: common.DefaultFreeTalkDurationMin}
		slog.InfoContext(ctx, "voice settings defaulted", "freeTalkMaxDurationMin", m.FreeTalkMaxDurationMin)
		return m, nil
	}
	if err != nil {
		appErr := common.FromDBError(err, "voice settings")
		logger.Report(ctx, "get voice settings failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "voice settings read", "freeTalkMaxDurationMin", m.FreeTalkMaxDurationMin)
	return m, nil
}

// Update validates and upserts the singleton.
func (s *VoiceSettingsService) Update(ctx context.Context, actor string, req requests.UpdateVoiceSettings) (*models.VoiceSetting, error) {
	if req.FreeTalkMaxDurationMin < 1 || req.FreeTalkMaxDurationMin > common.MaxFreeTalkDurationMin {
		return nil, common.BadRequest("free talk duration out of range")
	}
	m := &models.VoiceSetting{
		ID:                     true,
		FreeTalkMaxDurationMin: req.FreeTalkMaxDurationMin,
		UpdatedBy:              actor,
	}
	if err := s.settings.Upsert(ctx, m); err != nil {
		appErr := common.FromDBError(err, "voice settings")
		logger.Report(ctx, "update voice settings failed", appErr, "actor", actor)
		return nil, appErr
	}
	slog.InfoContext(ctx, "voice settings updated", "actor", actor, "freeTalkMaxDurationMin", m.FreeTalkMaxDurationMin)
	return m, nil
}
