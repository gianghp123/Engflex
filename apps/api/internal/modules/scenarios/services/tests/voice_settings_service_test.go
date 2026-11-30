package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/scenarios/dtos/requests"
	"engflex-api/internal/modules/scenarios/services"
)

func TestGetVoiceSettings(t *testing.T) {
	tests := []struct {
		name    string
		row     *models.VoiceSetting
		err     error
		want    int
		wantErr int
	}{
		{name: "row exists", row: &models.VoiceSetting{FreeTalkMaxDurationMin: 7}, want: 7},
		{name: "missing row uses default", err: gorm.ErrRecordNotFound, want: common.DefaultFreeTalkDurationMin},
		{name: "store error is 500", err: errors.New("db down"), wantErr: 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockVoiceSettingRepository(t)
			repo.EXPECT().Get(mock.Anything).Return(tt.row, tt.err).Once()
			svc := services.NewVoiceSettingsService(repo)
			got, err := svc.Get(context.Background())
			if tt.wantErr != 0 {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErr, appErr.Status)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.FreeTalkMaxDurationMin)
		})
	}
}

func TestUpdateVoiceSettings(t *testing.T) {
	tests := []struct {
		name    string
		minutes int
		wantErr int
	}{
		{name: "valid update", minutes: 7},
		{name: "fifteen accepted", minutes: 15},
		{name: "zero rejected", minutes: 0, wantErr: 400},
		{name: "over ceiling rejected", minutes: common.MaxFreeTalkDurationMin + 1, wantErr: 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockVoiceSettingRepository(t)
			if tt.wantErr == 0 {
				repo.EXPECT().Upsert(mock.Anything, mock.MatchedBy(func(m *models.VoiceSetting) bool {
					return m.ID && m.FreeTalkMaxDurationMin == tt.minutes && m.UpdatedBy == "admin_1"
				})).Return(nil).Once()
			}
			svc := services.NewVoiceSettingsService(repo)
			got, err := svc.Update(context.Background(), "admin_1", requests.UpdateVoiceSettings{
				FreeTalkMaxDurationMin: tt.minutes,
			})
			if tt.wantErr != 0 {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				assert.Equal(t, tt.wantErr, appErr.Status)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.minutes, got.FreeTalkMaxDurationMin)
		})
	}
}
