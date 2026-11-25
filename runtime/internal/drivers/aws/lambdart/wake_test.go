package lambdart_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

var errNotStarted = errors.New("the route did not start")

// wakeSlot is the time the scheduled wake of these tests is due.
func wakeSlot() time.Time { return time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC) }

// hourlyRoute is a schedule route that runs every hour.
func hourlyRoute() entries.Route {
	return entries.Route{
		Kind: entries.KindSchedule, Set: "policies", Agent: "refund", Address: "hourly UTC",
		Schedule: &entries.Schedule{Cadence: "hourly", Zone: "UTC"},
	}
}

// starts is a route starter that counts the runs it started and can be told to fail.
type starts struct {
	route   entries.Route
	started int
	fails   error
}

func (s *starts) Routes() []entries.Route { return []entries.Route{s.route} }

func (s *starts) StartScheduled(entries.Route) error {
	if s.fails != nil {
		return s.fails
	}
	s.started++
	return nil
}

func (s *starts) Skip(entries.Route, time.Time, string) {}

func (s *starts) StillGoing(entries.Route) bool { return false }

// wakeEvent is the scheduler's input for a wake of the route at the slot, written by the wakes driver's own writer
// with the time the scheduler fills in.
func wakeEvent(route entries.Route) string {
	return eventbridge.Input(wakes.Payload{
		Kind: wakes.KindRoute, Name: wakes.RouteName(route), At: wakeSlot().Format(time.RFC3339),
	})
}

// guardWake is the guard's own wake handler behind the Wake seam, over a store of its own, as guard wake runs it; it
// records each call's payload and time left.
type guardWake struct {
	starter  *starts
	handler  wakes.Handler
	payloads []string
	left     []time.Duration
}

func newGuardWake() *guardWake {
	g := &guardWake{starter: &starts{route: hourlyRoute()}}
	g.handler = wakes.Handler{
		Starter: g.starter, Claims: memory.New(), Scheduler: &wakestest.Recorder{},
		Now:    func() time.Time { return wakeSlot().Add(5 * time.Second) },
		Logger: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		Table: func() (*entries.Table, error) {
			return &entries.Table{Routes: []entries.Route{g.starter.route}}, nil
		},
	}
	return g
}

func (g *guardWake) seam(ctx context.Context, payload []byte, timeLeft time.Duration) error {
	g.payloads, g.left = append(g.payloads, string(payload)), append(g.left, timeLeft)
	wake, err := wakes.Parse(payload)
	if err != nil {
		return err
	}
	_, err = g.handler.Handle(ctx, wake)
	return err
}

func untouchedGuard(t *testing.T) string {
	t.Helper()
	return guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard's HTTP side was reached") }).URL
}

// @obligation AC-21 AC-23
// Covers AC-21
// Covers AC-23
func TestWakeAC21AC23AScheduledWakeRunsTheGuardsWakeHandlerOnceWithItsPayloadAndTimeLeft(t *testing.T) {
	g := newGuardWake()
	event := wakeEvent(g.starter.route)
	api := newFakeAPI(t, queued{id: "w", deadline: time.Now().Add(time.Minute), event: event})
	l := lambdaWithWake(api, untouchedGuard(t), g)
	once(t, l)
	a := api.answered("w")
	if a.kind != kindReply || string(a.raw) != wakeHandled {
		t.Fatalf("the wake got %+v %s", a, a.raw)
	}
	if len(g.payloads) != 1 || g.payloads[0] != event || g.left[0] <= 0 || g.starter.started != 1 {
		t.Fatalf("the seam got %q with %v left, and %d runs started", g.payloads, g.left, g.starter.started)
	}
}

func lambdaWithWake(api *fakeAPI, guardURL string, g *guardWake) lambdart.Loop {
	l := lambdart.Loop{API: api.address(), Guard: guardURL, Fallback: []byte(fixed)}
	l.Wake = g.seam
	l.Logf = func(string, ...any) {}
	return l
}

// @obligation AC-22
// Covers AC-22
func TestWakeAC22TheSameWakeDeliveredTwiceDoesItsWorkOnce(t *testing.T) {
	g := newGuardWake()
	event := wakeEvent(g.starter.route)
	api := newFakeAPI(t, queued{id: "w1", event: event}, queued{id: "w2", event: event})
	l := lambdaWithWake(api, untouchedGuard(t), g)
	once(t, l)
	once(t, l)
	if len(g.payloads) != 2 || g.starter.started != 1 || string(api.answered("w2").raw) != wakeHandled {
		t.Fatalf("two deliveries called the seam %d times and started %d runs", len(g.payloads), g.starter.started)
	}
}

// @obligation AC-24
// Covers AC-24
func TestWakeAC24AFailingWakeIsBaoriWakeFailedAndTheRetryRunsTheWorkOnce(t *testing.T) {
	g := newGuardWake()
	g.starter.fails = errNotStarted
	event := wakeEvent(g.starter.route)
	api := newFakeAPI(t, queued{id: "f", event: event}, queued{id: "r", event: event})
	l := lambdaWithWake(api, untouchedGuard(t), g)
	once(t, l)
	if a := api.answered("f"); a.kind != kindError || a.errorType != "Baori.WakeFailed" ||
		string(a.raw) != `{"errorType":"Baori.WakeFailed","errorMessage":"The guard did not handle the wake."}` {
		t.Fatalf("a failing wake got %+v %s", a, a.raw)
	}
	g.starter.fails = nil
	once(t, l)
	if a := api.answered("r"); string(a.raw) != wakeHandled || g.starter.started != 1 {
		t.Fatalf("the retry got %+v and started %d runs", a, g.starter.started)
	}
}

func TestWakeALoopWithNoWakeSeamReportsTheWakeAsFailed(t *testing.T) {
	api := newFakeAPI(t, queued{id: "n", event: wakeEvent(hourlyRoute())})
	once(t, loop(api, guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })))
	if a := api.answered("n"); a.kind != kindError || a.errorType != "Baori.WakeFailed" {
		t.Fatalf("a wake with no seam got %+v", a)
	}
}

// @obligation AC-25
// Covers AC-25
func TestWakeAC25AFrontDoorOrWebSocketBodyThatLooksLikeAWakeIsNeverAWake(t *testing.T) {
	body := wakeEvent(hourlyRoute())
	handler, reached := broadcaster(http.StatusNoContent)
	g := guard(t, handler)
	carried := func(e map[string]any) { e["body"] = body }
	api := newFakeAPI(t,
		queued{id: "door", event: doorEvent(t, "POST", "/api/runs", carried)},
		queued{id: "ws", event: socketEvent(t, routeDefault, "conn-1", carried)},
		queued{id: "extra", event: `{"kind":"route","name":"x","at":"2026-11-24T09:00:00Z","version":"2.0"}`},
	)
	w := newGuardWake()
	l := lambdaWithWake(api, g.URL, w)
	for range 3 {
		once(t, l)
	}
	if all := reached(); len(w.payloads) != 0 || len(all) != 2 || all[0].body != body || all[1].body != body {
		t.Fatalf("a body like a wake reached the wake seam %d times", len(w.payloads))
	}
	if a := api.answered("extra"); a.errorType != unknownType {
		t.Fatalf("a wake with a key the wakes driver never writes got %+v", a)
	}
}

// wakeHandled is the answer to a wake the guard handled, and unknownType the error type of an event no handler knows.
const (
	wakeHandled = `{"wake":"handled"}`
	unknownType = "Baori.UnknownEvent"
)
