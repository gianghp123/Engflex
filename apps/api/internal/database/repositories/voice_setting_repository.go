package repositories

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"engflex-api/internal/database/models"
)

// VoiceSettingRepository reads/writes the single-row voice-session settings.
type VoiceSettingRepository interface {
	Get(ctx context.Context) (*models.VoiceSetting, error)
	Upsert(ctx context.Context, m *models.VoiceSetting) error
}

type voiceSettingRepository struct{ db *gorm.DB }

func NewVoiceSettingRepository(db *gorm.DB) VoiceSettingRepository {
	return &voiceSettingRepository{db: db}
}

func (r *voiceSettingRepository) Get(ctx context.Context) (*models.VoiceSetting, error) {
	var m models.VoiceSetting
	if err := r.db.WithContext(ctx).First(&m, "id = true").Error; err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *voiceSettingRepository) Upsert(ctx context.Context, m *models.VoiceSetting) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(m).Error
}
