package tests

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/scenarios/controllers"
	"engflex-api/internal/modules/scenarios/services"
	"engflex-api/internal/server/middleware"
)

func TestVoiceSettingsAdminGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		role enums.UserRole
		want int
	}{
		{name: "user is forbidden", role: enums.UserRoleUser, want: http.StatusForbidden},
		{name: "admin passes", role: enums.UserRoleAdmin, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockVoiceSettingRepository(t)
			repo.EXPECT().Get(mock.Anything).Return(&models.VoiceSetting{
				ID: true, FreeTalkMaxDurationMin: 5,
			}, nil).Maybe()
			ctl := controllers.NewVoiceSettingsController(services.NewVoiceSettingsService(repo))
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set("role", tt.role)
				c.Next()
			}, middleware.RequireAdmin())
			r.GET("/admin/voice-settings", ctl.Get)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/voice-settings", nil))
			assert.Equal(t, tt.want, w.Code)
		})
	}
}

func TestVoiceSettingsUpdateBinds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := repomocks.NewMockVoiceSettingRepository(t)
	repo.EXPECT().Upsert(mock.Anything, mock.MatchedBy(func(m *models.VoiceSetting) bool {
		return m.FreeTalkMaxDurationMin == 7
	})).Return(nil).Once()
	ctl := controllers.NewVoiceSettingsController(services.NewVoiceSettingsService(repo))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/admin/voice-settings", bytes.NewBufferString(`{"freeTalkMaxDurationMin":7}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("userID", "admin_1")

	ctl.Update(c)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"freeTalkMaxDurationMin":7`)
}
