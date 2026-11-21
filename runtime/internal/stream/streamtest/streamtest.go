// Package streamtest is the one conformance test every live-update driver runs: resume from the last seq, a
// heartbeat below the driver's idle limit that keeps an idle stream open, and the reference rule, alike on SSE, the
// Pusher protocol and API Gateway WebSocket through the one broadcaster and the hub's seq numbering.
package streamtest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
)

// Client is what a driver's subscriber has been shown.
type Client interface {
	Seen() []stream.Event
	Beats() int
	Open() bool
}

// Driver is one driver under test: its heartbeat and idle limit, the clock it beats by, how an event of a run is
// stored, how a subscriber follows a run from a seq, and how a reference's href is fetched.
type Driver struct {
	Name   string
	Every  time.Duration
	Idle   time.Duration
	Clock  *Clock
	Append func(t testing.TB, runID string, e events.Event)
	Follow func(t testing.TB, runID string, from int) Client
	Body   func(t testing.TB, href string) []byte
	// Wait bounds each poll of the kit, Deadline when zero.
	Wait time.Duration
	// Handed says the driver has taken up a run's first event and times its heartbeat from it; the kit moves the
	// clock only after. Nil when a client seeing the event already means so, as on SSE.
	Handed func(runID string) bool
}

func (d Driver) within(tb testing.TB, what string, holds func() bool) {
	tb.Helper()
	most := d.Wait
	if most <= 0 {
		most = Deadline
	}
	WithinFor(tb, most, what, holds)
}

// Conform runs every case of the conformance test against a driver.
func Conform(t *testing.T, d Driver) {
	t.Helper()
	t.Run("ResumeFromLastSeq", func(t *testing.T) { ResumeFromLastSeq(t, d) })
	t.Run("IdleStreamStaysOpen", func(t *testing.T) { IdleStreamStaysOpen(t, d) })
	t.Run("ReferenceRule", func(t *testing.T) { ReferenceRule(t, d) })
}

func stepFinished(name string) events.Event {
	return events.Event{Type: events.TypeStepFinished, StepName: name}
}

// ResumeFromLastSeq stores five events, follows from seq 3, stores two more, and expects seq 3 to 7 once each in
// order.
func ResumeFromLastSeq(tb testing.TB, d Driver) {
	tb.Helper()
	runID := RunID()
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		d.Append(tb, runID, stepFinished(name))
	}
	client := d.Follow(tb, runID, 3)
	d.within(tb, "the replay from seq 3", func() bool { return len(client.Seen()) >= 3 })
	d.Append(tb, runID, stepFinished("f"))
	d.Append(tb, runID, stepFinished("g"))
	d.within(tb, "the live events after the replay", func() bool { return len(client.Seen()) >= 5 })
	seen := client.Seen()
	if len(seen) != 5 {
		tb.Fatalf("%s showed %d events, want seq 3 to 7 once each", d.Name, len(seen))
	}
	for i, e := range seen {
		if e.Seq != int64(3+i) || e.Run != runID {
			tb.Fatalf("%s showed seq %d of %s at place %d", d.Name, e.Seq, e.Run, i)
		}
	}
}

// IdleStreamStaysOpen follows a run with no events past one idle limit and expects heartbeats below that limit and
// the stream still open.
func IdleStreamStaysOpen(tb testing.TB, d Driver) {
	tb.Helper()
	if d.Every <= 0 || d.Every >= d.Idle {
		tb.Fatalf("%s beats every %v against an idle limit of %v", d.Name, d.Every, d.Idle)
	}
	runID := RunID()
	d.Append(tb, runID, events.Event{Type: events.TypeRunStarted})
	client := d.Follow(tb, runID, 0)
	d.within(tb, "the first event", func() bool { return len(client.Seen()) == 1 })
	if d.Handed != nil {
		d.within(tb, "the driver taking up the run", func() bool { return d.Handed(runID) })
	}
	step := min(d.Every/4, time.Minute)
	for moved := time.Duration(0); moved <= d.Idle; moved += step {
		d.within(tb, "a sleeper on the clock", func() bool { return d.Clock.Sleeping() > 0 })
		d.Clock.Advance(step)
		if moved >= d.Every+step {
			d.within(tb, "a heartbeat", func() bool { return client.Beats() > 0 })
		}
	}
	if client.Beats() < int(d.Idle/d.Every)-1 || !client.Open() {
		tb.Fatalf("%s gave %d heartbeats in one idle limit, open %v", d.Name, client.Beats(), client.Open())
	}
}

// ReferenceRule stores an event whose body is over MaxInline and expects the subscriber to be shown the frozen
// reference shape within MaxInline, whose href serves the whole body.
func ReferenceRule(tb testing.TB, d Driver) {
	tb.Helper()
	runID := RunID()
	big := events.Event{Type: events.TypeStepFinished, StepName: "big", Output: strings.Repeat("z", stream.MaxInline)}
	d.Append(tb, runID, big)
	client := d.Follow(tb, runID, 0)
	d.within(tb, "the large event", func() bool { return len(client.Seen()) == 1 })
	shown := client.Seen()[0]
	var body struct {
		Output *string           `json:"output"`
		Ref    *stream.Reference `json:"ref"`
	}
	if err := json.Unmarshal(shown.Body, &body); err != nil || body.Ref == nil || body.Output != nil ||
		len(shown.Body) > stream.MaxInline {
		tb.Fatalf("%s sent a large body inline or with no reference: %.200s", d.Name, shown.Body)
	}
	whole := d.Body(tb, body.Ref.Href)
	var served events.Event
	if err := json.Unmarshal(whole, &served); err != nil || served.Output != big.Output ||
		len(whole) != body.Ref.Bytes || body.Ref.MediaType != stream.RefMediaType {
		tb.Fatalf("%s's href did not serve the whole body", d.Name)
	}
}
