package streamtest_test

import (
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

// failing is a test the kit fails: a fatal is kept and ends the case's goroutine.
type failing struct {
	testing.TB
	failed bool
}

func (f *failing) Helper()               {}
func (f *failing) Fatal(...any)          { f.failed = true; runtime.Goexit() }
func (f *failing) Fatalf(string, ...any) { f.failed = true; runtime.Goexit() }

func expectFailure(t *testing.T, what string, run func(tb testing.TB)) {
	t.Helper()
	f := &failing{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(f)
	}()
	<-done
	if !f.failed {
		t.Errorf("the kit passed %s", what)
	}
}

// shown is a client that shows what the test gives it.
type shown struct {
	seen  []stream.Event
	beats int
	open  bool
}

func (s *shown) Seen() []stream.Event { return s.seen }
func (s *shown) Beats() int           { return s.beats }
func (s *shown) Open() bool           { return s.open }

func broken(client *shown, body func(testing.TB, string) []byte) streamtest.Driver {
	clock := streamtest.NewClock(time.Unix(0, 0))
	return streamtest.Driver{
		Name: "broken", Every: time.Minute, Idle: 2 * time.Minute, Clock: clock, Wait: 20 * time.Millisecond,
		Append: func(testing.TB, string, events.Event) {},
		Follow: func(testing.TB, string, int) streamtest.Client { return client },
		Body:   body,
	}
}

func events5(first int64) []stream.Event {
	var found []stream.Event
	for seq := first; seq < first+5; seq++ {
		found = append(found, stream.Event{Seq: seq})
	}
	return found
}

func none(testing.TB, string) []byte { return nil }

func TestTheKitFailsABrokenResume(t *testing.T) {
	expectFailure(t, "a replay that never came", func(tb testing.TB) {
		tb.Helper()
		streamtest.ResumeFromLastSeq(tb, broken(&shown{}, none))
	})
	expectFailure(t, "a duplicate", func(tb testing.TB) {
		tb.Helper()
		streamtest.ResumeFromLastSeq(tb, broken(&shown{seen: append(events5(3), stream.Event{Seq: 8})}, none))
	})
	expectFailure(t, "the wrong seq", func(tb testing.TB) {
		tb.Helper()
		streamtest.ResumeFromLastSeq(tb, broken(&shown{seen: events5(1)}, none))
	})
}

func TestTheKitFailsABrokenHeartbeat(t *testing.T) {
	expectFailure(t, "a heartbeat over the idle limit", func(tb testing.TB) {
		tb.Helper()
		d := broken(&shown{}, none)
		d.Every = d.Idle
		streamtest.IdleStreamStaysOpen(tb, d)
	})
	expectFailure(t, "no heartbeat", func(tb testing.TB) {
		tb.Helper()
		streamtest.IdleStreamStaysOpen(tb, broken(&shown{seen: events5(1)[:1]}, none))
	})
}

func TestTheKitFailsABrokenReference(t *testing.T) {
	inline := stream.Event{Seq: 1, Body: json.RawMessage(`{"output":"x"}`)}
	expectFailure(t, "a large body inline", func(tb testing.TB) {
		tb.Helper()
		streamtest.ReferenceRule(tb, broken(&shown{seen: []stream.Event{inline}}, none))
	})
	ref := stream.Event{Seq: 1, Body: json.RawMessage(
		`{"ref":{"href":"/x","bytes":1,"sha256":"a","mediaType":"application/json"}}`)}
	expectFailure(t, "an href that serves nothing", func(tb testing.TB) {
		tb.Helper()
		streamtest.ReferenceRule(tb, broken(&shown{seen: []stream.Event{ref}}, none))
	})
	w := streamtest.NewWorld(t, &fanout{})
	expectFailure(t, "an href that is not kept", func(tb testing.TB) {
		tb.Helper()
		w.Body(tb, "/api/runs/r/refs/none")
	})
	w.Log.Append("bad", events.Custom("x", map[string]any{"bad": make(chan int)}))
	expectFailure(t, "an event that cannot be encoded", func(tb testing.TB) {
		tb.Helper()
		w.Replay(tb, "bad", 0, &streamtest.Collector{})
	})
	expectFailure(t, "a poll that never holds", func(tb testing.TB) {
		tb.Helper()
		streamtest.WithinFor(tb, time.Millisecond, "nothing", func() bool { return false })
	})
}
