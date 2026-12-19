package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/config"
	"engflex-api/internal/llm"
)

type probeOut struct {
	Answer string `json:"answer"`
}

func testServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, llm.LLMClient) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv, llm.NewHTTPLLMClient(config.LLMConfig{
		BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 5 * time.Second,
	})
}

func TestCompleteStructured(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		status  int
		raw     bool
		wantErr bool
		want    string
	}{
		{name: "exact json", body: `{"answer":"yes"}`, status: http.StatusOK, want: "yes"},
		{name: "markdown fenced", body: "here:\n```json\n{\"answer\":\"yes\"}\n```", status: http.StatusOK, want: "yes"},
		{name: "leading prose", body: "Sure. {\"answer\":\"yes\"} done.", status: http.StatusOK, want: "yes"},
		{name: "no json", body: "no braces here", status: http.StatusOK, wantErr: true},
		{name: "empty choices", body: `{"choices":[]}`, status: http.StatusOK, raw: true, wantErr: true},
		{name: "server error", body: "boom", status: http.StatusBadGateway, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, client := testServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/chat/completions", r.URL.Path)
				assert.Equal(t, "Bearer k", r.Header.Get("Authorization"))
				var req map[string]any
				require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
				rf, _ := req["response_format"].(map[string]any)
				assert.Equal(t, "json_schema", rf["type"])
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				if tt.raw {
					_, _ = w.Write([]byte(tt.body))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []any{map[string]any{"message": map[string]any{"content": tt.body}}},
				})
			})
			var out probeOut
			schema := map[string]any{"type": "object"}
			err := client.CompleteStructured(context.Background(), []llm.Message{{Role: "user", Content: "p"}}, &out, "probe", schema)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, out.Answer)
		})
	}
}

func TestCompleteStructuredHeadersAndMessages(t *testing.T) {
	var gotUA, gotSession string
	var gotMessages []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotSession = r.Header.Get("x-opencode-session")
		var req struct {
			Messages []map[string]any `json:"messages"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		gotMessages = req.Messages
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": `{"answer":"yes"}`}}},
		})
	}))
	defer srv.Close()

	client := llm.NewHTTPLLMClient(config.LLMConfig{
		BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 5 * time.Second,
		UserAgent: "engflex-voice/0.1",
	}, llm.WithHeader("x-opencode-session", "engflex-analyze"))
	var out probeOut
	err := client.CompleteStructured(context.Background(), []llm.Message{
		{Role: "system", Content: "brief"},
		{Role: "user", Content: `{"utterance":"hello"}`},
	}, &out, "probe", map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, "engflex-voice/0.1", gotUA)
	assert.Equal(t, "engflex-analyze", gotSession)
	require.Len(t, gotMessages, 2)
	assert.Equal(t, "system", gotMessages[0]["role"])
	assert.Equal(t, "brief", gotMessages[0]["content"])
	assert.Equal(t, "user", gotMessages[1]["role"])
}

func TestCompleteStructuredLogsProviderErrorDiagnostics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "json_validate_failed",
				"message": "Generated JSON does not match schema: private learner text",
				"type":    "invalid_request_error",
				"param":   "",
			},
		})
	}))
	defer srv.Close()

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	client := llm.NewHTTPLLMClient(config.LLMConfig{
		BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 5 * time.Second,
	})
	var out probeOut
	err := client.CompleteStructured(context.Background(),
		[]llm.Message{{Role: "user", Content: "confidential learner paragraph"}},
		&out, "probe", map[string]any{"type": "object"})
	require.Error(t, err)

	var line map[string]any
	require.NoError(t, json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &line))
	assert.Equal(t, "llm call", line["msg"])
	assert.Equal(t, "error", line["status"])
	assert.Equal(t, float64(http.StatusBadRequest), line["status_code"])
	assert.Equal(t, "json_validate_failed", line["error_code"])
	assert.Equal(t, "invalid_request_error", line["error_type"])
	assert.NotContains(t, buf.String(), "private learner text")
	assert.NotContains(t, buf.String(), "confidential learner paragraph")
}

func TestCompleteStructuredRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"refusal": "I can't help with that", "content": "",
			}}},
		})
	}))
	defer srv.Close()
	client := llm.NewHTTPLLMClient(config.LLMConfig{
		BaseURL: srv.URL, APIKey: "k", Model: "m", Timeout: 5 * time.Second,
		UserAgent: "engflex-voice/0.1",
	})
	var out probeOut
	err := client.CompleteStructured(context.Background(), []llm.Message{{Role: "user", Content: "p"}}, &out, "probe", map[string]any{"type": "object"})
	require.Error(t, err)
	assert.ErrorIs(t, err, llm.ErrRefused)
}
