package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"engflex-api/config"
	"engflex-api/internal/server"
)

// TestPaymentSepayWebhookDoesNotRequireClerkAuth guards /payments/sepay/webhook
// against accidentally gaining RequireAuth: SePay calls it server-to-server
// with no Clerk token, relying on its own Authorization header check for
// security instead. A 401 with the handler's own {"success":false} body
// (rather than Clerk's missing-bearer-token error envelope) confirms the
// request reached the handler instead of being blocked earlier.
func TestPaymentSepayWebhookDoesNotRequireClerkAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := server.NewRouter(nil, config.Config{Cors: config.CorsConfig{AllowedOrigins: []string{"http://localhost:3000"}}}, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/payments/sepay/webhook", nil))

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), `"success":false`)
}
