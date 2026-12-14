package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/voice"
)

func TestHTTPTTSClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		assert.Equal(t, "burn", r.PostFormValue("text"))
		assert.Equal(t, "en", r.PostFormValue("lang"))
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write([]byte("wav-bytes"))
	}))
	t.Cleanup(server.Close)

	client := voice.NewHTTPTTSClient(server.URL, time.Second)
	got, err := client.TTS(context.Background(), "burn", "en")

	require.NoError(t, err)
	assert.Equal(t, []byte("wav-bytes"), got)
}

func TestHTTPTTSClientStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	client := voice.NewHTTPTTSClient(server.URL, time.Second)
	_, err := client.TTS(context.Background(), "burn", "en")

	require.Error(t, err)
}
