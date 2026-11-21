package relay_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/relay"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

type recorder struct {
	mu    sync.Mutex
	got   []stream.Event
	beats []string
	fail  error
}

func (r *recorder) Name() string { return "recorder" }

func (r *recorder) Publish(_ context.Context, e stream.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, e)
	return r.fail
}

func (r *recorder) Heartbeat(_ context.Context, run string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.beats = append(r.beats, run)
	return r.fail
}

func (r *recorder) heal() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fail = nil
}

func (r *recorder) events() []stream.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]stream.Event(nil), r.got...)
}

func (r *recorder) beaten() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.beats)
}

func text(delta string) events.Event {
	return events.Custom(events.NameModelText, map[string]any{"delta": delta})
}

// @obligation AC-75
func TestTextIsForwardedInWholeBatches(t *testing.T) {
	r := &recorder{}
	w := streamtest.NewWorld(t, r)
	for _, token := range strings.Split("one token at a time is never sent", " ") {
		w.Hub.Text("run-1", text(token))
	}
	streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
	if len(r.events()) != 0 {
		t.Fatal("text was forwarded before its window passed")
	}
	w.Clock.Advance(relay.Window)
	streamtest.Within(t, "one batch", func() bool { return len(r.events()) == 1 })
	batch := r.events()[0]
	var body struct {
		Batch []events.Event `json:"batch"`
	}
	if batch.Type != relay.TypeText || batch.Seq != 0 || json.Unmarshal(batch.Body, &body) != nil ||
		len(body.Batch) != 8 {
		t.Fatalf("eight tokens were not forwarded as one batch: %s", batch.Body)
	}
}

func TestStoredEventsInSeqOrderPagedAndHeartbeats(t *testing.T) {
	r := &recorder{}
	w := streamtest.NewWorld(t, r)
	for range 1201 {
		w.Log.Append("run-2", events.Event{Type: events.TypeStepFinished})
	}
	w.Append(t, "run-2", events.Event{Type: events.TypeRunFinished})
	streamtest.Within(t, "every event", func() bool { return len(r.events()) == 1202 })
	for i, e := range r.events() {
		if e.Seq != int64(i+1) {
			t.Fatalf("event %d went with seq %d", i, e.Seq)
		}
	}
	w.Append(t, "run-3", events.Event{Type: events.TypeRunStarted})
	streamtest.Within(t, "run-3 started", func() bool { return len(r.events()) == 1203 })
	for r.beaten() == 0 {
		streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
		w.Clock.Advance(time.Minute)
	}
	if relay.Heartbeat(r) != relay.DefaultHeartbeat {
		t.Fatal("a driver naming no heartbeat was not given the default")
	}
}

func TestFailuresAreLoggedAndTheRelayGoesOn(t *testing.T) {
	r := &recorder{fail: errors.New("down")}
	w := streamtest.NewWorld(t, r)
	w.Hub.Text("run-4", text("hi"))
	w.Append(t, "run-4", events.Event{Type: events.TypeRunStarted})
	streamtest.Within(t, "the event tried", func() bool { return len(r.events()) == 1 })
	streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
	w.Clock.Advance(relay.Window)
	streamtest.Within(t, "the batch tried", func() bool { return len(r.events()) == 2 })
	big := events.Event{Type: events.TypeStepFinished, Output: strings.Repeat("x", stream.MaxInline)}
	w.Append(t, "run-4", big)
	streamtest.Within(t, "the large event tried as a reference", func() bool {
		r.heal()
		for _, e := range r.events() {
			if e.Seq == 2 && strings.Contains(string(e.Body), `"ref"`) && len(e.Body) <= stream.MaxInline {
				return true
			}
		}
		w.Hub.Notify("run-4")
		return false
	})
}

type broken struct{}

func (broken) Events(string, int) ([]events.Event, error) { return nil, errors.New("closed") }

func TestAReadFailureIsLogged(t *testing.T) {
	r := &recorder{}
	hub := events.NewHub()
	clock := streamtest.NewClock(time.Unix(0, 0))
	rel := relay.New(relay.Options{Hub: hub, Events: broken{}, Broadcast: r, Clock: clock})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = rel.Run(ctx)
	}()
	hub.Notify("run-5")
	streamtest.Within(t, "the ticker asleep", func() bool { return clock.Sleeping() > 0 })
	clock.Advance(relay.Window)
	cancel()
	<-done
	if len(r.events()) != 0 {
		t.Fatal("an event was published from a failed read")
	}
}

type paced struct{ recorder }

func (*paced) HeartbeatEvery() time.Duration { return time.Minute }
func (*paced) IdleLimit() time.Duration      { return 2 * time.Minute }

func TestAPacedDriverAndAnEventThatCannotBeEncoded(t *testing.T) {
	r := &paced{}
	if relay.Heartbeat(r) != time.Minute {
		t.Fatal("a paced driver's own heartbeat was not used")
	}
	w := streamtest.NewWorld(t, r)
	w.Hub.Text("run-6", events.Custom(events.NameModelText, map[string]any{"bad": make(chan int)}))
	w.Append(t, "run-6", events.Custom("x", map[string]any{"bad": make(chan int)}))
	streamtest.Within(t, "the ticker asleep", func() bool { return w.Clock.Sleeping() > 0 })
	w.Clock.Advance(relay.Window)
	streamtest.Within(t, "the ticker asleep again", func() bool { return w.Clock.Sleeping() > 0 })
	if len(r.events()) != 0 {
		t.Fatal("an event that cannot be encoded was published")
	}
}
