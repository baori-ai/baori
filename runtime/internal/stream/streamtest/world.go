package streamtest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pages"
	"github.com/baori-ai/baori/runtime/internal/stream/refs"
	"github.com/baori-ai/baori/runtime/internal/stream/relay"
)

// Log is a run database of events alone, numbering each run's events from 1 as the store does.
type Log struct {
	mu   sync.Mutex
	runs map[string][]events.Event
}

// Append keeps an event under the next seq of its run and gives that seq.
func (l *Log) Append(runID string, e events.Event) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs == nil {
		l.runs = map[string][]events.Event{}
	}
	e.RunID, e.Seq = runID, len(l.runs[runID])+1
	l.runs[runID] = append(l.runs[runID], e)
	return e.Seq
}

// Events reads a run's events from a seq on.
func (l *Log) Events(runID string, from int) ([]events.Event, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	found := []events.Event{}
	for _, e := range l.runs[runID] {
		if e.Seq >= from {
			found = append(found, e)
		}
	}
	return found, nil
}

// World is a hub, its run database and a relay handing every run to one broadcaster, on a hand-moved clock.
type World struct {
	Hub   *events.Hub
	Log   *Log
	Clock *Clock
	relay *relay.Relay
}

// NewWorld starts a relay to the broadcaster, stopped when the test ends.
func NewWorld(tb testing.TB, b stream.Broadcaster) *World {
	tb.Helper()
	return NewWorldOn(tb, b, events.NewHub(), &Log{})
}

// NewWorldOn is NewWorld over a hub and run database the driver already reads.
func NewWorldOn(tb testing.TB, b stream.Broadcaster, hub *events.Hub, log *Log) *World {
	tb.Helper()
	w := &World{Hub: hub, Log: log, Clock: NewClock(time.UnixMilli(1793714400000))}
	r := relay.New(relay.Options{Hub: w.Hub, Events: w.Log, Broadcast: b, Clock: w.Clock})
	w.relay = r
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = r.Run(ctx)
	}()
	tb.Cleanup(func() {
		stop()
		<-done
	})
	return w
}

// Handed says the relay has handed on an event of the run to the broadcaster, so the run's heartbeat is timed from
// a moment the test has not yet moved the clock past.
func (w *World) Handed(runID string) bool {
	return w.relay.Handed(runID)
}

// Append stores an event of a run and tells the hub, as the engine does.
func (w *World) Append(_ testing.TB, runID string, e events.Event) {
	w.Log.Append(runID, e)
	w.Hub.Notify(runID)
}

// Replay shows a collector a run's stored events from a seq on, in pages and through the reference rule, as a
// reconnecting client reads them from the event stream before the live events.
func (w *World) Replay(tb testing.TB, runID string, from int, c *Collector) {
	tb.Helper()
	for {
		page, _ := pages.Read(w.Log, runID, from)
		for _, e := range page {
			reduced, err := w.reduce(runID, e)
			if err != nil {
				tb.Fatal(err)
			}
			c.Add(stream.Event{Run: runID, Seq: int64(e.Seq), Type: e.Type, Body: reduced})
			from = e.Seq + 1
		}
		if !pages.Full(page) {
			return
		}
	}
}

func (w *World) reduce(runID string, e events.Event) (json.RawMessage, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	return stream.Reduce(runID, int64(e.Seq), body, w.Hub.Refs())
}

// Body fetches a reference's href from the hub's references, as a caller with permission on the run.
func (w *World) Body(tb testing.TB, href string) []byte {
	tb.Helper()
	mux := http.NewServeMux()
	mux.Handle(refs.Pattern, refs.Handler(w.Hub.Refs(), func(*http.Request, string) bool { return true }))
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, href, http.NoBody)
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, r)
	if answer.Code != http.StatusOK {
		tb.Fatalf("fetching %s answered %d", href, answer.Code)
	}
	return answer.Body.Bytes()
}

// Collector is the client side every driver shares: events by seq from the seq it resumes at, a duplicate or an
// earlier event dropped, shown in seq order, and the heartbeats counted.
type Collector struct {
	From   int64
	mu     sync.Mutex
	seen   map[int64]stream.Event
	beats  int
	closed bool
}

// Add keeps an event unless its seq is already kept or before From; an event with no seq, such as model text, is not
// kept.
func (c *Collector) Add(e stream.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil {
		c.seen = map[int64]stream.Event{}
	}
	if e.Seq > 0 && e.Seq >= c.From {
		c.seen[e.Seq] = e
	}
}

// Beat counts one heartbeat.
func (c *Collector) Beat() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.beats++
}

// Close marks the stream closed.
func (c *Collector) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

// Seen gives the kept events in seq order.
func (c *Collector) Seen() []stream.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	found := make([]stream.Event, 0, len(c.seen))
	for _, e := range c.seen {
		found = append(found, e)
	}
	slices.SortFunc(found, func(a, b stream.Event) int { return int(a.Seq - b.Seq) })
	return found
}

// Beats is how many heartbeats arrived.
func (c *Collector) Beats() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.beats
}

// Open says the stream was not closed.
func (c *Collector) Open() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed
}

// Deadline bounds how long Within polls.
const Deadline = 10 * time.Second

// Within polls a condition until it holds or Deadline passes; it never sleeps for a fixed time.
func Within(tb testing.TB, what string, holds func() bool) {
	tb.Helper()
	WithinFor(tb, Deadline, what, holds)
}

// WithinFor polls a condition until it holds or the given time passes.
func WithinFor(tb testing.TB, most time.Duration, what string, holds func() bool) {
	tb.Helper()
	deadline := time.Now().Add(most)
	for !holds() {
		if time.Now().After(deadline) {
			tb.Fatalf("%s did not happen within the deadline", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// RunID gives a fresh random run id, so no two conformance cases share a run.
func RunID() string {
	return "conformance-" + strings.ToLower(rand.Text())
}
