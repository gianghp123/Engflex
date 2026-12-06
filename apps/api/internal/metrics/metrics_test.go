package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/voice"
)

func ginRouter(m *Metrics) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(m.GinMiddleware())
	r.GET("/things/:id", func(c *gin.Context) { c.Status(http.StatusCreated) })
	r.GET("/boom", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })
	return r
}

func TestGinMiddlewareRecordsRouteMethodAndStatus(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantRoute  string
		wantStatus string
	}{
		{name: "matched route uses the template", path: "/things/42", wantRoute: "/things/:id", wantStatus: "201"},
		{name: "unmatched collapses", path: "/missing", wantRoute: "unmatched", wantStatus: "404"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New()
			r := ginRouter(m)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			assert.Equal(t, float64(1),
				testutil.ToFloat64(m.httpTotal.WithLabelValues(tt.wantRoute, http.MethodGet, tt.wantStatus)))
			assert.Equal(t, 1, testutil.CollectAndCount(m.httpDuration))
		})
	}
}

func TestHandlerServesTheRegistry(t *testing.T) {
	m := New()

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "go_goroutines")

	m.httpTotal.WithLabelValues("/x", "GET", "200").Inc()
	after := httptest.NewRecorder()
	m.Handler().ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	assert.Contains(t, after.Body.String(), "http_requests_total")
}

type fakeVoiceClient struct {
	offerStatus   int
	offerErr      error
	startErr      error
	transcriptErr error
}

func (f *fakeVoiceClient) Start(context.Context, voice.StartRequest) (*voice.StartResponse, error) {
	return &voice.StartResponse{SessionID: "eng-1"}, f.startErr
}

func (f *fakeVoiceClient) End(context.Context, string) error {
	return f.offerErr
}

func (f *fakeVoiceClient) Offer(context.Context, string, string, []byte) ([]byte, int, error) {
	return []byte(`{}`), f.offerStatus, f.offerErr
}

func (f *fakeVoiceClient) AnalyzeTurn(context.Context, voice.AnalyzeTurnRequest) (*voice.AnalyzeTurnResponse, error) {
	return &voice.AnalyzeTurnResponse{}, nil
}

func (f *fakeVoiceClient) Transcript(context.Context, string, string, string) (*responses.TranscriptResult, error) {
	return &responses.TranscriptResult{}, f.transcriptErr
}

func (f *fakeVoiceClient) Transcribe(context.Context, string, []byte, string) (*responses.TranscribeResult, error) {
	return &responses.TranscribeResult{}, nil
}

func TestWrapVoiceClientRecordsOpsAndStatuses(t *testing.T) {
	tests := []struct {
		name   string
		op     string
		status string
		mutate func(*fakeVoiceClient)
		call   func(voice.VoiceClient)
	}{
		{
			name: "start ok", op: "start", status: "ok",
			call: func(c voice.VoiceClient) { _, _ = c.Start(context.Background(), voice.StartRequest{}) },
		},
		{
			name: "start error", op: "start", status: "error",
			mutate: func(f *fakeVoiceClient) { f.startErr = context.DeadlineExceeded },
			call:   func(c voice.VoiceClient) { _, _ = c.Start(context.Background(), voice.StartRequest{}) },
		},
		{
			name: "offer 429", op: "offer", status: "429",
			mutate: func(f *fakeVoiceClient) { f.offerStatus = http.StatusTooManyRequests },
			call:   func(c voice.VoiceClient) { _, _, _ = c.Offer(context.Background(), "s", http.MethodPost, nil) },
		},
		{
			name: "offer transport", op: "offer", status: "error",
			mutate: func(f *fakeVoiceClient) { f.offerErr = context.DeadlineExceeded },
			call:   func(c voice.VoiceClient) { _, _, _ = c.Offer(context.Background(), "s", http.MethodPost, nil) },
		},
		{
			name: "transcript status error", op: "transcript", status: "409",
			mutate: func(f *fakeVoiceClient) {
				f.transcriptErr = &voice.TranscriptStatusError{Path: "/transcript", Status: http.StatusConflict}
			},
			call: func(c voice.VoiceClient) { _, _ = c.Transcript(context.Background(), "c", "send", "x") },
		},
		{
			name: "end ok", op: "end", status: "ok",
			call: func(c voice.VoiceClient) { _ = c.End(context.Background(), "s") },
		},
		{
			name: "transcribe ok", op: "transcribe", status: "ok",
			call: func(c voice.VoiceClient) { _, _ = c.Transcribe(context.Background(), "c", nil, "audio/wav") },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := New()
			fake := &fakeVoiceClient{offerStatus: http.StatusOK}
			if tt.mutate != nil {
				tt.mutate(fake)
			}
			tt.call(m.WrapVoiceClient(fake))

			got := testutil.ToFloat64(m.voiceTotal.WithLabelValues(tt.op, tt.status))
			assert.Equal(t, float64(1), got)
			assert.Equal(t, 1, testutil.CollectAndCount(m.voiceDuration))
		})
	}
}

func TestStartWithEmptyAddrIsNoop(t *testing.T) {
	m := New()
	m.Start("") // must not listen, must not panic
	assert.NotNil(t, m.Handler())
}
