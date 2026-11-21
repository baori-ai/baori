package events_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

func TestNotifyWakesTheSubscriberOfThatRunOnly(t *testing.T) {
	hub := events.NewHub()
	woken, cancelWoken := hub.Subscribe("run-1")
	defer cancelWoken()
	other, cancelOther := hub.Subscribe("run-2")
	defer cancelOther()
	hub.Notify("run-1")
	select {
	case <-woken:
	default:
		t.Errorf("the subscriber of run-1 was not woken")
	}
	select {
	case <-other:
		t.Errorf("the subscriber of run-2 was woken")
	default:
	}
}

func TestNotifyNeverBlocksOnAFullChannel(t *testing.T) {
	hub := events.NewHub()
	ch, cancel := hub.Subscribe("run")
	defer cancel()
	hub.Notify("run")
	hub.Notify("run")
	hub.Notify("run")
	<-ch
	select {
	case <-ch:
		t.Errorf("got a second wake-up, want the one kept")
	default:
	}
}

func TestCancelRemovesTheSubscriber(t *testing.T) {
	hub := events.NewHub()
	first, cancelFirst := hub.Subscribe("run")
	second, cancelSecond := hub.Subscribe("run")
	defer cancelSecond()
	cancelFirst()
	hub.Notify("run")
	select {
	case <-first:
		t.Errorf("a removed subscriber was woken")
	default:
	}
	<-second
	cancelSecond()
	hub.Notify("run")
	select {
	case <-second:
		t.Errorf("a removed subscriber was woken")
	default:
	}
}

type published struct {
	mu  sync.Mutex
	got []stream.Event
}

func (p *published) Name() string                            { return "published" }
func (p *published) Heartbeat(context.Context, string) error { return nil }

func (p *published) Publish(_ context.Context, e stream.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, e)
	return nil
}

func (p *published) events() []stream.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]stream.Event(nil), p.got...)
}

// @obligation AC-76
func TestOversizedEventSentAsReference(t *testing.T) {
	p := &published{}
	w := streamtest.NewWorld(t, p)
	big := events.Event{Type: events.TypeStepFinished, Output: strings.Repeat("o", stream.MaxInline+1)}
	w.Append(t, "run-big", big)
	streamtest.Within(t, "the publish", func() bool { return len(p.events()) == 1 })
	sent := p.events()[0]
	var shape struct {
		Output *string           `json:"output"`
		Ref    *stream.Reference `json:"ref"`
	}
	if json.Unmarshal(sent.Body, &shape) != nil || shape.Ref == nil || shape.Output != nil ||
		len(sent.Body) > stream.MaxInline || sent.Seq != 1 {
		t.Fatalf("the large event was sent inline: %.120s", sent.Body)
	}
	var served events.Event
	if json.Unmarshal(w.Body(t, shape.Ref.Href), &served) != nil || served.Output != big.Output {
		t.Fatal("the href did not serve the whole body")
	}
	if body, found := w.Hub.Refs().Ref("run-big", shape.Ref.SHA256); !found || len(body) != shape.Ref.Bytes {
		t.Fatal("the hub's references do not keep the body")
	}
}

func TestWatchersAreToldOfStoredEventsNotText(t *testing.T) {
	hub := events.NewHub()
	var told []string
	hub.Watch(func(runID string) { told = append(told, runID) })
	hub.Notify("run-1")
	hub.Text("run-1", events.Custom(events.NameModelText, map[string]any{"delta": "x"}))
	if len(told) != 1 || told[0] != "run-1" {
		t.Fatalf("the watcher was told %v", told)
	}
}
