package lambdart_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

type slotClock struct{}

func (slotClock) Now() time.Time { return wakeSlot() }

// guardControl is the guard's own handling of a control event behind the Control seam, over a store of its own that
// counts how often it was read.
type guardControl struct {
	*memory.Store
	service *controls.Service
	reads   int
	calls   int
	fails   error
}

func (g *guardControl) Control() (store.ControlState, error) {
	g.reads++
	return g.Store.Control()
}

func newGuardControl(t *testing.T) *guardControl {
	t.Helper()
	g := &guardControl{Store: memory.New()}
	service, err := controls.New(g, slotClock{})
	if err != nil {
		t.Fatal(err)
	}
	g.service = service
	for id, status := range map[string]string{
		"run_1": store.RunRunning, "run_2": store.RunWaiting, "run_3": store.RunCompleted,
	} {
		if err := g.CreateRun(store.Run{ID: id, Status: status, Created: wakeSlot()}); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func (g *guardControl) seam(_ context.Context, raw []byte) (json.RawMessage, error) {
	g.calls++
	if g.fails != nil {
		return nil, g.fails
	}
	event, err := gateevent.Read(raw)
	if err != nil {
		return nil, err
	}
	answer, err := command.Event(g.service, g, event)
	if err != nil {
		return nil, err
	}
	return json.Marshal(answer)
}

// inForce is the control in force, read beside the counting.
func (g *guardControl) inForce(t *testing.T) string {
	t.Helper()
	held, err := g.Store.Control()
	if err != nil {
		t.Fatal(err)
	}
	return held.Action
}

func controlEvent(t *testing.T, control, signer string) string {
	t.Helper()
	event := gateevent.New(control, signer, "the key abc", wakeSlot())
	if control == gateevent.ReleaseStop {
		event.Issued = event.At
	}
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func lambdaWithControl(api *fakeAPI, guardURL string, control lambdart.ControlFunc) lambdart.Loop {
	return lambdart.Loop{
		API: api.address(), Guard: guardURL, Fallback: []byte(fixed), Control: control, Logf: func(string, ...any) {},
	}
}

// The exact bytes of a raise, sent as the body of a request to the function address, of a front door request and of a
// WebSocket message, inside a queue record, and as the name of a scheduled wake, change no control: each is that
// carrier's own content.
//
// @obligation AC-85
func TestAC85TheControlBytesAtADoorAQueueOrAScheduleChangeNoControl(t *testing.T) {
	body := controlEvent(t, gateevent.RaiseStop, gateevent.SignerEgret)
	carried := func(e map[string]any) { e["body"] = body }
	handler, _ := broadcaster(http.StatusNoContent)
	record, err := json.Marshal(map[string]any{"Records": []any{map[string]any{"body": body}}})
	if err != nil {
		t.Fatal(err)
	}
	wake, err := json.Marshal(map[string]any{"kind": "route", "name": body, "at": "2026-11-24T09:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	carriers := []queued{
		{id: "address", event: urlEvent(t, carried)},
		{id: "front", event: doorEvent(t, "POST", "/api/controls/emergency-stop", carried)},
		{id: "message", event: socketEvent(t, routeDefault, "conn-1", carried)},
		{id: "queue", event: string(record)},
		{id: "schedule", event: string(wake)},
	}
	g := newGuardControl(t)
	api := newFakeAPI(t, carriers...)
	l := lambdaWithControl(api, guard(t, handler).URL, g.seam)
	for range carriers {
		once(t, l)
	}
	if g.calls != 0 || g.inForce(t) != store.ControlNone {
		t.Fatalf("AC-85 the control bytes reached the guard %d times and %q is in force", g.calls, g.inForce(t))
	}
}

// As a direct invoke the same events raise the stop flag, read the database and read what waiting runs need, and a
// person's release clears the flag.
//
// @obligation AC-85
func TestAC85AsADirectInvokeAControlEventIsDone(t *testing.T) {
	g := newGuardControl(t)
	ask := func(control, signer string) gateevent.Answer {
		t.Helper()
		api := newFakeAPI(t, queued{
			id: "c", deadline: time.Now().Add(time.Minute), event: controlEvent(t, control, signer),
		})
		once(t, lambdaWithControl(api, untouchedGuard(t), g.seam))
		var answer gateevent.Answer
		if a := api.answered("c"); a.kind != kindReply || json.Unmarshal(a.raw, &answer) != nil {
			t.Fatalf("AC-85 %s got %+v %s", control, a, a.raw)
		}
		return answer
	}
	if got := ask(gateevent.WakeDatabase, gateevent.SignerEgret); g.reads == 0 || got.InForce != store.ControlNone {
		t.Fatalf("AC-85 the wake read the database %d times and answered %+v", g.reads, got)
	}
	pins := ask(gateevent.ReadPins, gateevent.SignerEgret).Pins
	want := `"unrecorded":{"oldest_started_at":"2026-11-24T09:00:00Z","runs":2}`
	if !strings.Contains(string(pins), want) {
		t.Fatalf("AC-85 the pins are %s, want %s", pins, want)
	}
	got := ask(gateevent.RaiseStop, gateevent.SignerEgret)
	if g.inForce(t) != store.ControlEmergencyStop || got.InForce != store.ControlEmergencyStop || got.Running != 1 {
		t.Fatalf("AC-85 the raise answered %+v with %q in force", got, g.inForce(t))
	}
	ask(gateevent.ReleaseStop, gateevent.SignerPerson)
	if g.inForce(t) != store.ControlNone {
		t.Fatalf("AC-85 a person's release left %q in force", g.inForce(t))
	}
}

// @obligation AC-85
func TestAC85AnUnknownControlOrAReleaseNoPersonSignedNeverReachesTheGuard(t *testing.T) {
	raise := controlEvent(t, gateevent.RaiseStop, gateevent.SignerEgret)
	for name, event := range map[string]string{
		"unknown control":        controlEvent(t, "scaling.set", gateevent.SignerPerson),
		"release by Egret":       controlEvent(t, gateevent.ReleaseStop, gateevent.SignerEgret),
		"no signer":              controlEvent(t, gateevent.RaiseStop, ""),
		"a field nobody knows":   strings.Replace(raise, "{", `{"force":true,`, 1),
		"a time that is none":    strings.Replace(raise, "2026-11-24T09:00:00Z", "now", 1),
		"a version beside it":    strings.Replace(raise, "{", `{"version":"2.0",`, 1),
		"a request beside it":    strings.Replace(raise, "{", `{"requestContext":{"domainName":"x"},`, 1),
		"the mark and no more":   `{"baori":"control"}`,
		"the mark and a warm up": `{"baori":"control","wake":"wake"}`,
	} {
		g := newGuardControl(t)
		api := newFakeAPI(t, queued{id: "c", event: event})
		once(t, lambdaWithControl(api, untouchedGuard(t), g.seam))
		if a := api.answered("c"); a.kind != kindError || a.errorType != "Baori.ControlRefused" || g.calls != 0 {
			t.Errorf("AC-85 %s got %+v after %d calls", name, a, g.calls)
		}
	}
}

func TestAControlTheGuardDidNotApplyIsAnInvocationErrorWithNoDetail(t *testing.T) {
	event := controlEvent(t, gateevent.RaiseStop, gateevent.SignerEgret)
	silent := func(context.Context, []byte) (json.RawMessage, error) { return nil, nil }
	failing := func(context.Context, []byte) (json.RawMessage, error) { return nil, errors.New("password=hunter2") }
	for _, c := range []struct {
		seam lambdart.ControlFunc
		want string
	}{{failing, "Baori.ControlFailed"}, {silent, "Baori.ControlFailed"}, {nil, "Baori.ControlRefused"}} {
		api := newFakeAPI(t, queued{id: "c", event: event})
		once(t, lambdaWithControl(api, untouchedGuard(t), c.seam))
		if a := api.answered("c"); a.kind != kindError || a.errorType != c.want ||
			strings.Contains(string(a.raw), "hunter2") {
			t.Errorf("got %+v %s, want %s", a, a.raw, c.want)
		}
	}
}
