package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/config"
	"engflex-api/internal/dictionary"
)

func TestFreeClient_IPA(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		want      string
		wantNoIPA bool
		wantErr   bool
	}{
		{
			name:   "top-level phonetic wins",
			status: http.StatusOK,
			body: `[{"word":"punctual","phonetic":"/ˈpʌŋktjʊəl/",
				"phonetics":[{"text":"/ˈpʌŋktʃuəl/","audio":"x.mp3"}]}]`,
			want: "ˈpʌŋktjʊəl",
		},
		{
			name:   "falls back to phonetics text",
			status: http.StatusOK,
			body:   `[{"word":"punctual","phonetics":[{"text":"[ˈpʌŋktʃuəl]"}]}]`,
			want:   "ˈpʌŋktʃuəl",
		},
		{
			name:      "no ipa is ErrNoIPA",
			status:    http.StatusOK,
			body:      `[{"word":"give up","phonetics":[]}]`,
			wantNoIPA: true,
		},
		{
			name:      "404 is ErrNoIPA",
			status:    http.StatusNotFound,
			body:      `{"title":"No Definitions Found"}`,
			wantNoIPA: true,
		},
		{
			name:    "500 is an error, not a no-ipa answer",
			status:  http.StatusInternalServerError,
			body:    `upstream down`,
			wantErr: true,
		},
		{
			name:    "malformed json is an error",
			status:  http.StatusOK,
			body:    `{`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/punctual", r.URL.Path)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)

			client := dictionary.NewFreeClient(config.DictionaryConfig{
				BaseURL: srv.URL,
				Timeout: time.Second,
			})
			got, err := client.IPA(context.Background(), "punctual")
			if tt.wantNoIPA {
				require.ErrorIs(t, err, dictionary.ErrNoIPA)
				return
			}
			if tt.wantErr {
				require.Error(t, err)
				assert.NotErrorIs(t, err, dictionary.ErrNoIPA)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFreeClient_EmptyTerm(t *testing.T) {
	client := dictionary.NewFreeClient(config.DictionaryConfig{})
	_, err := client.IPA(context.Background(), "  ")
	require.ErrorIs(t, err, dictionary.ErrNoIPA)
}

func TestFreeClient_Normalize(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/ˈpʌŋktjʊəl/", "ˈpʌŋktjʊəl"},
		{"[ˈpʌŋktjʊəl]", "ˈpʌŋktjʊəl"},
		{"  ˈpʌŋk  tʃu əl  ", "ˈpʌŋk tʃu əl"},
		{"", ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, dictionary.NormalizeIPA(tt.in))
	}
}
