package streamtest_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

// fanout is the smallest broadcaster: it hands every event and heartbeat of a run to that run's collectors.
type fanout struct {
	mu   sync.Mutex
	subs map[string][]*streamtest.Collector
}

func (f *fanout) Name() string                  { return "fanout" }
func (f *fanout) HeartbeatEvery() time.Duration { return 5 * time.Minute }
func (f *fanout) IdleLimit() time.Duration      { return 10 * time.Minute }

func (f *fanout) of(run string) []*streamtest.Collector {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*streamtest.Collector(nil), f.subs[run]...)
}

func (f *fanout) Publish(_ context.Context, e stream.Event) error {
	for _, c := range f.of(e.Run) {
		c.Add(e)
	}
	return nil
}

func (f *fanout) Heartbeat(_ context.Context, run string) error {
	for _, c := range f.of(run) {
		c.Beat()
	}
	return nil
}

// held is a fanout whose relay hands nothing on until the kit asks whether it took the run up, as a relay running
// behind a loaded machine's test does.
type held struct {
	*fanout
	open chan struct{}
}

func (h held) Publish(ctx context.Context, e stream.Event) error {
	<-h.open
	return h.fanout.Publish(ctx, e)
}

func driver(t *testing.T) streamtest.Driver {
	t.Helper()
	return driverOver(t, &fanout{subs: map[string][]*streamtest.Collector{}}, nil)
}

func driverOver(t *testing.T, f *fanout, b stream.Broadcaster) streamtest.Driver {
	t.Helper()
	if b == nil {
		b = f
	}
	w := streamtest.NewWorld(t, b)
	return streamtest.Driver{
		Name: f.Name(), Every: f.HeartbeatEvery(), Idle: f.IdleLimit(), Clock: w.Clock, Append: w.Append,
		Body: w.Body, Handed: w.Handed,
		Follow: func(tb testing.TB, runID string, from int) streamtest.Client {
			tb.Helper()
			c := &streamtest.Collector{From: int64(from)}
			f.mu.Lock()
			f.subs[runID] = append(f.subs[runID], c)
			f.mu.Unlock()
			w.Replay(tb, runID, from, c)
			return c
		},
	}
}

// @obligation AC-81
func TestTheKitPassesTheSmallestDriver(t *testing.T) {
	streamtest.Conform(t, driver(t))
}

// @obligation AC-73
func TestIdleStreamStaysOpen(t *testing.T) {
	streamtest.IdleStreamStaysOpen(t, driver(t))
}

func TestTheIdleCaseWaitsForTheRelayToTakeUpTheRun(t *testing.T) {
	f := &fanout{subs: map[string][]*streamtest.Collector{}}
	h := held{fanout: f, open: make(chan struct{})}
	d := driverOver(t, f, h)
	handed, opened := d.Handed, sync.Once{}
	d.Handed = func(runID string) bool {
		opened.Do(func() { close(h.open) })
		return handed(runID)
	}
	streamtest.IdleStreamStaysOpen(t, d)
}

func TestCollectorAndClock(t *testing.T) {
	c := &streamtest.Collector{}
	c.Add(stream.Event{Seq: 2})
	c.Add(stream.Event{Seq: 1})
	c.Add(stream.Event{Seq: 2})
	c.Add(stream.Event{Type: "model.text"})
	(&streamtest.Collector{From: 3}).Add(stream.Event{Seq: 2})
	if seen := c.Seen(); len(seen) != 2 || seen[0].Seq != 1 || !c.Open() {
		t.Fatalf("the collector showed %v", seen)
	}
	c.Close()
	if c.Open() {
		t.Fatal("a closed stream reads open")
	}
	clock := streamtest.NewClock(time.Unix(0, 0))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if clock.Sleep(ctx, time.Hour) == nil || clock.Sleeping() != 0 {
		t.Fatal("a sleep whose context ended did not end")
	}
	log := &streamtest.Log{}
	log.Append("r", events.Event{Type: events.TypeRunStarted})
	if found, _ := log.Events("r", 2); len(found) != 0 {
		t.Fatal("the log read before its seq")
	}
}
