package chat

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func msg(id string) Message {
	return Message{ID: id, UserID: "u", Body: id, CreatedAt: time.Now()}
}

// receive waits briefly for one message; the hub is asynchronous, so a bare
// non-blocking read would be flaky.
func receive(t *testing.T, sub *Subscription) (Message, bool) {
	t.Helper()
	select {
	case m, ok := <-sub.Events:
		return m, ok
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for a message")
		return Message{}, false
	}
}

func TestHub_PublishReachesSubscriber(t *testing.T) {
	h := NewHub()
	sub, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer sub.Close()

	if err := h.Publish(context.Background(), msg("m1")); err != nil {
		t.Fatalf("publish: %v", err)
	}
	got, ok := receive(t, sub)
	if !ok || got.ID != "m1" {
		t.Fatalf("got %+v ok=%v, want m1", got, ok)
	}
}

// The whole reason the hub is a single goroutine: the backlog snapshot and
// the channel registration must be one atomic step, so a message published
// concurrently lands in exactly one of them.
func TestHub_BacklogAndLiveNeverOverlap(t *testing.T) {
	h := NewHub()
	h.Seed([]Message{msg("seed1"), msg("seed2")})

	sub, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer sub.Close()

	if len(sub.Backlog) != 2 {
		t.Fatalf("backlog = %d, want 2", len(sub.Backlog))
	}
	if err := h.Publish(context.Background(), msg("live")); err != nil {
		t.Fatalf("publish: %v", err)
	}
	got, _ := receive(t, sub)
	if got.ID != "live" {
		t.Fatalf("live message = %q, want live", got.ID)
	}
	for _, b := range sub.Backlog {
		if b.ID == "live" {
			t.Fatal("message appeared in both the backlog and the stream")
		}
	}
}

func TestHub_SeedTrimsToReplayDepth(t *testing.T) {
	h := NewHub()
	seed := make([]Message, replayDepth+10)
	for i := range seed {
		seed[i] = msg(fmt.Sprintf("m%d", i))
	}
	h.Seed(seed)

	sub, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer sub.Close()

	if len(sub.Backlog) != replayDepth {
		t.Fatalf("backlog = %d, want %d", len(sub.Backlog), replayDepth)
	}
	// Trimming must keep the newest, not the oldest.
	if last := sub.Backlog[len(sub.Backlog)-1].ID; last != fmt.Sprintf("m%d", len(seed)-1) {
		t.Fatalf("newest backlog entry = %q, want the last seeded message", last)
	}
}

// The important one: a reader that stops draining must be evicted without
// the healthy reader missing anything.
//
// Each message is read by the healthy subscriber before the next is
// published, which is what makes this deterministic. Publishing the whole
// burst up front would race the reader's scheduling, and a healthy reader
// that had not been scheduled yet would overflow too — correct behaviour
// from the hub, but it would make the test flaky rather than meaningful.
func TestHub_OverflowEvictsOnlyTheStalledSubscriber(t *testing.T) {
	h := NewHub()
	stalled, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe stalled: %v", err)
	}
	healthy, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe healthy: %v", err)
	}
	defer healthy.Close()

	total := subscriberBuffer + 10
	for i := range total {
		want := fmt.Sprintf("m%d", i)
		if err := h.Publish(context.Background(), msg(want)); err != nil {
			t.Fatalf("publish %d: %v", i, err)
		}
		// Healthy never accumulates more than one message, so it can never
		// be the one that overflows.
		got, ok := receive(t, healthy)
		if !ok {
			t.Fatalf("healthy subscriber was evicted at %q", want)
		}
		if got.ID != want {
			t.Fatalf("healthy subscriber got %q, want %q", got.ID, want)
		}
	}

	// The stalled subscriber never read: its buffer filled at
	// subscriberBuffer and the hub dropped it. Drain what it did buffer,
	// then confirm the channel is closed with the overflow reason.
	drained := 0
	for range stalled.Events {
		drained++
	}
	if drained != subscriberBuffer {
		t.Fatalf("stalled buffered %d messages, want %d", drained, subscriberBuffer)
	}
	if err := stalled.Err(); !errors.Is(err, ErrSubscriberOverflow) {
		t.Fatalf("stalled err = %v, want ErrSubscriberOverflow", err)
	}
}

func TestHub_DrainClosesSubscribersAndRefusesNewOnes(t *testing.T) {
	h := NewHub()
	sub, err := h.Subscribe(context.Background())
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	select {
	case <-h.Quit():
		t.Fatal("Quit fired before Drain")
	default:
	}

	h.Drain()

	select {
	case <-h.Quit():
	default:
		t.Fatal("Quit did not fire on Drain")
	}
	if _, ok := <-sub.Events; ok {
		t.Fatal("subscriber channel stayed open through Drain")
	}
	if err := sub.Err(); !errors.Is(err, ErrDrained) {
		t.Fatalf("err = %v, want ErrDrained", err)
	}
	if _, err := h.Subscribe(context.Background()); !errors.Is(err, ErrDrained) {
		t.Fatalf("Subscribe after Drain = %v, want ErrDrained", err)
	}
	if err := h.Publish(context.Background(), msg("late")); !errors.Is(err, ErrDrained) {
		t.Fatalf("Publish after Drain = %v, want ErrDrained", err)
	}
	// Close after the broker already dropped us must not panic.
	sub.Close()
	sub.Close()
	h.Drain()
}

// Hammers register/unregister against a concurrent fan-out. The assertion
// is the race detector plus "nothing deadlocks"; readers deliberately make
// no claim about how much they receive, since a subscriber that joins after
// the publisher finished would legitimately receive nothing. Reads are
// bounded so that case cannot hang the suite.
func TestHub_ConcurrentSubscribeAndPublish(t *testing.T) {
	h := NewHub()
	stop := make(chan struct{})
	var wg sync.WaitGroup

	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, err := h.Subscribe(context.Background())
			if err != nil {
				return
			}
			defer sub.Close()
			for range 10 {
				select {
				case _, ok := <-sub.Events:
					if !ok {
						return
					}
				case <-stop:
					return
				}
			}
		}()
	}

	for i := range 200 {
		_ = h.Publish(context.Background(), msg(fmt.Sprintf("m%d", i)))
	}
	close(stop)
	wg.Wait()
}
