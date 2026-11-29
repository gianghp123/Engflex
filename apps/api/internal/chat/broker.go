// Package chat delivers community-room messages to connected readers.
//
// The implementation here is in-process: the API runs as a single instance,
// so a goroutine holding a map of subscribers is enough. The Broker
// interface exists anyway so a Redis pub/sub implementation can replace it
// without touching the controller — PUBLISH in place of the fan-out loop,
// PSubscribe in place of the subscriber map, with the same per-subscriber
// buffer and overflow policy.
package chat

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// Message is one chat line as it travels to readers. It mirrors the stored
// row rather than wrapping it: everything a client renders is here, and the
// display name is resolved separately on the read path.
type Message struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

var (
	// ErrSubscriberOverflow ends a subscription that stopped draining its
	// channel. See the overflow policy on Publish.
	ErrSubscriberOverflow = errors.New("chat: subscriber fell too far behind")
	// ErrDrained is returned once the server has begun shutting down.
	ErrDrained = errors.New("chat: broker is draining")
)

const (
	// subscriberBuffer is roughly 20-30 seconds of a lively room. Past it a
	// client is not slow, it is gone.
	subscriberBuffer = 64
	// replayDepth caps the in-memory history handed to a new connection.
	replayDepth = 50
	// commandBuffer lets a burst of publishes queue instead of blocking the
	// HTTP handler that produced them. A full buffer is real backpressure
	// and blocking the publisher is the correct response to it.
	commandBuffer = 128
)

// Broker is the seam between the SSE controller and however messages are
// actually distributed.
type Broker interface {
	// Subscribe registers a reader and returns the recent history as it
	// stood at that exact moment. See the hub's Subscribe for why the
	// backlog and the registration have to happen together.
	Subscribe(ctx context.Context) (*Subscription, error)
	Publish(ctx context.Context, m Message) error
	// Seed primes the replay history, typically from the database at boot.
	Seed(messages []Message)
	// Quit fires when the server starts shutting down, so stream handlers
	// can return instead of being severed mid-frame.
	Quit() <-chan struct{}
	// Drain stops accepting subscribers and releases the existing ones.
	Drain()
}

// Subscription is one reader's view of the room.
type Subscription struct {
	// Events is closed by the broker when the subscription ends; the
	// handler only ever reads from it. Check Err to learn why it closed.
	Events <-chan Message
	// Backlog is the recent history at the instant of subscribing.
	Backlog []Message

	sub    *subscriber
	closed sync.Once
	cancel func()
}

// Close unregisters the reader. Safe to call more than once, and safe to
// call after the broker already dropped this subscription.
func (s *Subscription) Close() {
	s.closed.Do(s.cancel)
}

// Err reports why Events closed: ErrSubscriberOverflow, ErrDrained, or nil
// for an ordinary unsubscribe.
func (s *Subscription) Err() error {
	if p := s.sub.err.Load(); p != nil {
		return *p
	}
	return nil
}

type subscriber struct {
	ch   chan Message
	once sync.Once
	err  atomic.Pointer[error]
}

// drop closes the channel exactly once. Two paths reach it — overflow
// eviction and ordinary unsubscribe — and both run on the hub goroutine, so
// the Once guards against a double close rather than a data race.
func (s *subscriber) drop(err error) {
	s.once.Do(func() {
		if err != nil {
			s.err.Store(&err)
		}
		close(s.ch)
	})
}

type hubState struct {
	subs map[*subscriber]struct{}
	ring []Message
}

// hub serialises every mutation onto one goroutine fed by a command
// channel, rather than guarding a map with a mutex.
//
// The reason is the replay race. A new reader needs both the recent history
// and a live channel, and anything published between those two steps must
// land in exactly one of them. Running both inside a single command makes
// that atomic by construction. A mutex would force a choice between holding
// the lock across the whole fan-out (one slow reader stalls every new
// connection) or copying the subscriber set per message — and would still
// leave the gap between snapshot and registration open.
type hub struct {
	cmds    chan func(*hubState)
	quit    chan struct{}
	drained atomic.Bool
}

// NewHub starts the broker goroutine. It runs until the process exits;
// Drain releases the readers but deliberately leaves the goroutine up so
// that unsubscribe commands still in flight have somewhere to land.
func NewHub() Broker {
	h := &hub{
		cmds: make(chan func(*hubState), commandBuffer),
		quit: make(chan struct{}),
	}
	go h.run()
	return h
}

func (h *hub) run() {
	state := &hubState{subs: make(map[*subscriber]struct{})}
	for fn := range h.cmds {
		fn(state)
	}
}

func (h *hub) Quit() <-chan struct{} { return h.quit }

func (h *hub) Subscribe(_ context.Context) (*Subscription, error) {
	if h.drained.Load() {
		return nil, ErrDrained
	}
	type reply struct {
		sub     *subscriber
		backlog []Message
	}
	out := make(chan reply, 1)
	h.cmds <- func(s *hubState) {
		sub := &subscriber{ch: make(chan Message, subscriberBuffer)}
		s.subs[sub] = struct{}{}
		backlog := make([]Message, len(s.ring))
		copy(backlog, s.ring)
		out <- reply{sub: sub, backlog: backlog}
	}
	r := <-out

	return &Subscription{
		Events:  r.sub.ch,
		Backlog: r.backlog,
		sub:     r.sub,
		cancel: func() {
			h.cmds <- func(s *hubState) {
				if _, ok := s.subs[r.sub]; ok {
					delete(s.subs, r.sub)
				}
				r.sub.drop(nil)
			}
		},
	}, nil
}

func (h *hub) Publish(_ context.Context, m Message) error {
	if h.drained.Load() {
		return ErrDrained
	}
	h.cmds <- func(s *hubState) {
		s.ring = appendCapped(s.ring, m, replayDepth)
		for sub := range s.subs {
			select {
			case sub.ch <- m:
			default:
				// The load-bearing line: the hub never blocks on a send, so
				// one stalled reader cannot delay the room. The handler turns
				// the closed channel into an `overflow` event, the browser
				// reconnects, and the fresh backlog heals the gap.
				delete(s.subs, sub)
				sub.drop(ErrSubscriberOverflow)
			}
		}
	}
	return nil
}

func (h *hub) Seed(messages []Message) {
	h.cmds <- func(s *hubState) {
		if len(messages) > replayDepth {
			messages = messages[len(messages)-replayDepth:]
		}
		s.ring = append(s.ring[:0], messages...)
	}
}

func (h *hub) Drain() {
	if h.drained.Swap(true) {
		return
	}
	close(h.quit)
	done := make(chan struct{})
	h.cmds <- func(s *hubState) {
		for sub := range s.subs {
			delete(s.subs, sub)
			sub.drop(ErrDrained)
		}
		close(done)
	}
	<-done
}

// appendCapped keeps the newest max entries. Repeated re-slicing lets the
// backing array drift forward until append reallocates at the current
// length, so memory stays bounded at roughly max.
func appendCapped(ring []Message, m Message, max int) []Message {
	ring = append(ring, m)
	if len(ring) > max {
		ring = ring[len(ring)-max:]
	}
	return ring
}
