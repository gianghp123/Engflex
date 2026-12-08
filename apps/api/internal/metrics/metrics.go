// Package metrics exposes the API's Prometheus surface and the middleware
// that feeds it. It is deliberately separate from the Gin engine: the API
// port is publicly routed, so /metrics lives on its own internal listener
// (METRICS_ADDR) and is never mounted on the public router.
package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/voice"
)

// Metrics owns the API's registry and every instrumented surface.
type Metrics struct {
	registry *prometheus.Registry

	httpTotal            *prometheus.CounterVec
	httpDuration         *prometheus.HistogramVec
	voiceTotal           *prometheus.CounterVec
	voiceDuration        *prometheus.HistogramVec
	voiceTransportErrors *prometheus.CounterVec
}

// New builds a fresh registry (Go + process collectors included).
func New() *Metrics {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		registry: registry,
		httpTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "HTTP requests handled, by route template, method and status.",
		}, []string{"route", "method", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request handling duration.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"route", "method"}),
		voiceTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "voice_client_requests_total",
			Help: "Go -> engine requests, by operation and outcome.",
		}, []string{"op", "status"}),
		voiceDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "voice_client_duration_seconds",
			Help:    "Go -> engine request duration.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30, 65},
		}, []string{"op"}),
		voiceTransportErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "voice_client_transport_errors_total",
			Help: "Go -> engine transport failures (no HTTP status).",
		}, []string{"op"}),
	}
	registry.MustRegister(
		m.httpTotal, m.httpDuration, m.voiceTotal, m.voiceDuration, m.voiceTransportErrors,
	)
	return m
}

// GinMiddleware records every request after the handler ran. The route label
// is the Gin template (never the raw path) so cardinality stays bounded.
func (m *Metrics) GinMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		m.httpTotal.WithLabelValues(route, c.Request.Method, strconv.Itoa(c.Writer.Status())).Inc()
		m.httpDuration.WithLabelValues(route, c.Request.Method).Observe(time.Since(started).Seconds())
	}
}

// Handler is the /metrics handler for the dedicated listener.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Start launches the internal listener. A failure is logged and never stops
// the API; an empty addr disables the listener.
func (m *Metrics) Start(addr string) {
	if addr == "" {
		slog.Info("metrics listener disabled", "reason", "METRICS_ADDR is empty")
		return
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           m.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("metrics listener failed", "addr", addr, "error", err)
		}
	}()
	slog.Info("metrics listener up", "addr", addr)
}

// WrapVoiceClient instruments one engine client. A nil Metrics returns the
// client unchanged, so tests can build the router without metrics.
func (m *Metrics) WrapVoiceClient(next voice.VoiceClient) voice.VoiceClient {
	if m == nil || next == nil {
		return next
	}
	return &instrumentedVoiceClient{next: next, metrics: m}
}

type instrumentedVoiceClient struct {
	next    voice.VoiceClient
	metrics *Metrics
}

func (c *instrumentedVoiceClient) record(op string, started time.Time, status string, err error) {
	c.metrics.voiceDuration.WithLabelValues(op).Observe(time.Since(started).Seconds())
	c.metrics.voiceTotal.WithLabelValues(op, status).Inc()
	if err != nil && status == "error" {
		c.metrics.voiceTransportErrors.WithLabelValues(op).Inc()
	}
}

func (c *instrumentedVoiceClient) Start(ctx context.Context, req voice.StartRequest) (*voice.StartResponse, error) {
	started := time.Now()
	res, err := c.next.Start(ctx, req)
	status := "ok"
	if err != nil {
		status = "error"
	}
	c.record("start", started, status, err)
	return res, err
}

func (c *instrumentedVoiceClient) Offer(ctx context.Context, engineSessionID, method string, body []byte) ([]byte, int, error) {
	started := time.Now()
	res, statusCode, err := c.next.Offer(ctx, engineSessionID, method, body)
	status := strconv.Itoa(statusCode)
	if err != nil {
		status = "error"
	}
	c.record("offer", started, status, err)
	return res, statusCode, err
}

func (c *instrumentedVoiceClient) End(ctx context.Context, engineSessionID string) error {
	started := time.Now()
	err := c.next.End(ctx, engineSessionID)
	status := "ok"
	if err != nil {
		status = "error"
	}
	c.record("end", started, status, err)
	return err
}

func (c *instrumentedVoiceClient) AnalyzeTurn(ctx context.Context, req voice.AnalyzeTurnRequest) (*voice.AnalyzeTurnResponse, error) {
	started := time.Now()
	res, err := c.next.AnalyzeTurn(ctx, req)
	status := "ok"
	if err != nil {
		status = "error"
	}
	c.record("analyze", started, status, err)
	return res, err
}

func (c *instrumentedVoiceClient) Transcript(ctx context.Context, conversationID, action, text string) (*responses.TranscriptResult, error) {
	started := time.Now()
	res, err := c.next.Transcript(ctx, conversationID, action, text)
	status := "ok"
	var statusErr *voice.TranscriptStatusError
	if errors.As(err, &statusErr) {
		status = strconv.Itoa(statusErr.Status)
	} else if err != nil {
		status = "error"
	}
	c.record("transcript", started, status, err)
	return res, err
}

func (c *instrumentedVoiceClient) Transcribe(ctx context.Context, conversationID string, audio []byte, mime string) (*responses.TranscribeResult, error) {
	started := time.Now()
	res, err := c.next.Transcribe(ctx, conversationID, audio, mime)
	status := "ok"
	var statusErr *voice.TranscriptStatusError
	if errors.As(err, &statusErr) {
		status = strconv.Itoa(statusErr.Status)
	} else if err != nil {
		status = "error"
	}
	c.record("transcribe", started, status, err)
	return res, err
}
