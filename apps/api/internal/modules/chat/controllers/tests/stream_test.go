package tests

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/chat"
	"engflex-api/internal/modules/chat/controllers"
)

// newStreamServer mounts only the SSE handler, without RequireAuth, so the
// wire format can be exercised without a live Clerk token. Stream reads
// nothing from ChatService — it talks to the broker alone — which is why a
// nil service is safe here.
func newStreamServer(t *testing.T, broker chat.Broker) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/stream", controllers.NewChatController(nil, broker, nil).Stream)
	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	return srv
}

// readFrame returns the next SSE block (everything up to a blank line).
func readFrame(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var b strings.Builder
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			if b.Len() > 0 {
				return b.String()
			}
			t.Fatalf("read frame: %v", err)
		}
		if line == "\n" {
			return b.String()
		}
		b.WriteString(line)
	}
}

func openStream(t *testing.T, srv *httptest.Server) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/stream", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp, bufio.NewReader(resp.Body)
}

func TestStream_HeadersAndRetryFrame(t *testing.T) {
	broker := chat.NewHub()
	srv := newStreamServer(t, broker)
	resp, reader := openStream(t, srv)

	if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	// Without this an nginx-style proxy buffers the body and the stream
	// looks dead to the browser.
	if got := resp.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", got)
	}
	if got := resp.Header.Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	if frame := readFrame(t, reader); !strings.Contains(frame, "retry: 3000") {
		t.Fatalf("first frame = %q, want the retry directive", frame)
	}
}

func TestStream_ReplaysBacklogThenLiveMessages(t *testing.T) {
	broker := chat.NewHub()
	broker.Seed([]chat.Message{
		{ID: "old1", UserID: "u1", Body: "history one", CreatedAt: time.Now()},
		{ID: "old2", UserID: "u2", Body: "history two", CreatedAt: time.Now()},
	})
	srv := newStreamServer(t, broker)
	_, reader := openStream(t, srv)

	readFrame(t, reader) // retry
	for _, want := range []string{"history one", "history two"} {
		frame := readFrame(t, reader)
		if !strings.HasPrefix(frame, "event: message") || !strings.Contains(frame, want) {
			t.Fatalf("backlog frame = %q, want a message frame containing %q", frame, want)
		}
	}

	if err := broker.Publish(context.Background(), chat.Message{
		ID: "live1", UserID: "u3", Body: "live one", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	frame := readFrame(t, reader)
	if !strings.Contains(frame, "live one") {
		t.Fatalf("live frame = %q, want it to contain the published body", frame)
	}
}

// The regression that would otherwise surface only in production: without
// Drain, http.Server.Shutdown waits on a stream that never ends.
func TestStream_DrainSendsByeAndClosesTheStream(t *testing.T) {
	broker := chat.NewHub()
	srv := newStreamServer(t, broker)
	_, reader := openStream(t, srv)
	readFrame(t, reader) // retry

	// Read on a goroutine but assert on the test's own: readFrame calls
	// t.Fatalf, and from a spawned goroutine that only runtime.Goexit's
	// the reader, leaving the real failure to surface as an unrelated
	// timeout. Hand the bytes back instead and judge them here.
	done := make(chan string, 1)
	go func() {
		var rest strings.Builder
		for {
			line, err := reader.ReadString('\n')
			rest.WriteString(line)
			if err != nil {
				break
			}
		}
		done <- rest.String()
	}()

	broker.Drain()

	select {
	case tail := <-done:
		// Both arms of the handler's select have to announce the
		// shutdown; Drain closes the quit channel and the subscriber
		// channel together, so which one wins is a coin toss.
		if !strings.Contains(tail, "event: bye") {
			t.Fatalf("frames after drain = %q, want one carrying event: bye", tail)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stream stayed open through Drain — Shutdown would hang on it")
	}
}

func TestStream_RefusedOnceDrained(t *testing.T) {
	broker := chat.NewHub()
	broker.Drain()
	srv := newStreamServer(t, broker)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/stream", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
}

// A client that goes away must release its broker subscription rather than
// leaving the hub fanning messages into a dead socket.
func TestStream_ClientDisconnectReleasesSubscriber(t *testing.T) {
	broker := chat.NewHub()
	srv := newStreamServer(t, broker)

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/stream", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	readFrame(t, bufio.NewReader(resp.Body)) // retry, proves the handler is live
	cancel()
	_ = resp.Body.Close()

	// Drain blocks on the hub goroutine, so it returning at all proves the
	// hub is not wedged on the departed subscriber.
	drained := make(chan struct{})
	go func() {
		broker.Drain()
		close(drained)
	}()
	select {
	case <-drained:
	case <-time.After(5 * time.Second):
		t.Fatal("hub did not settle after the client disconnected")
	}
}

// Documents why Drain exists at all, by measuring both orderings.
//
// http.Server.Shutdown waits for every connection to fall idle, and an SSE
// stream never does. Draining first releases the handlers, so Shutdown
// returns in milliseconds; skipping it makes Shutdown sit until its
// deadline and then sever the stream mid-frame.
func TestShutdown_DrainFirstOrItWaitsOutTheDeadline(t *testing.T) {
	tests := []struct {
		name      string
		drain     bool
		timeout   time.Duration
		wantUnder time.Duration
		wantErr   bool
	}{
		{name: "drain first returns at once", drain: true, timeout: 15 * time.Second, wantUnder: 3 * time.Second},
		{name: "without drain it blocks to the deadline", drain: false, timeout: 1500 * time.Millisecond, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			broker := chat.NewHub()
			engine := gin.New()
			engine.GET("/stream", controllers.NewChatController(nil, broker, nil).Stream)
			srv := httptest.NewServer(engine)
			defer srv.Close()

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/stream", nil)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			// The retry frame proves the stream is live and holding the
			// connection open.
			if _, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil {
				t.Fatalf("stream never opened: %v", err)
			}

			start := time.Now()
			if tt.drain {
				broker.Drain()
			}
			ctx, cancel := context.WithTimeout(context.Background(), tt.timeout)
			defer cancel()
			shutdownErr := srv.Config.Shutdown(ctx)
			elapsed := time.Since(start)

			if tt.wantErr {
				if shutdownErr == nil {
					t.Fatal("expected Shutdown to time out on the live stream")
				}
				t.Logf("without Drain, Shutdown blocked %s and then failed: %v", elapsed, shutdownErr)
				broker.Drain()
				return
			}
			if shutdownErr != nil {
				t.Fatalf("shutdown returned %v", shutdownErr)
			}
			if elapsed > tt.wantUnder {
				t.Fatalf("shutdown took %s, want under %s", elapsed, tt.wantUnder)
			}
			t.Logf("with Drain, Shutdown returned in %s", elapsed)
		})
	}
}
