package callback_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/engine/ledger"
	"github.com/baori-ai/baori/runtime/internal/engine/modelcall"
	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/chat"
	"github.com/baori-ai/baori/runtime/internal/models/openai"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// host is the run as one parked step sees it: it records what was emitted and settled.
type host struct {
	refuse  bool
	emitted []map[string]any
	settled []*events.Cost
	invalid bool
}

func (h *host) Emit(_ string, value map[string]any) { h.emitted = append(h.emitted, value) }
func (h *host) Reserve(string, *events.Cost) *ledger.Refusal {
	if h.refuse {
		return &ledger.Refusal{}
	}
	return nil
}
func (h *host) Settle(_ string, cost *events.Cost, _ bool) { h.settled = append(h.settled, cost) }
func (h *host) Park(*ledger.Refusal, string) bool          { return false }
func (h *host) StopOnce(string) bool                       { return false }
func (h *host) Sleep(context.Context, time.Duration) error { return nil }
func (h *host) Now() time.Time                             { return time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) }
func (h *host) Text(string, int, string)                   {}
func (h *host) Check(output any) (any, error) {
	if h.invalid {
		return nil, errors.New("type is missing")
	}
	return output, nil
}

// broken is a Responses API that refuses every call.
type broken struct{}

func (broken) Do(*http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusBadRequest)
	return rec.Result(), nil
}

const keyOutcome = "outcome"

func quiet() modelcall.Step {
	return modelcall.Step{Path: stepPath, Name: "classify", Model: "quiet", Connections: []string{"openai:read"}}
}

func TestFR52AStepParksOnlyWhenTheSwitchPicksCallbackAndItsCallStarted(t *testing.T) {
	park := callback.Parking{RunID: firstRun, Attempt: 1}
	if _, parked := callback.Park(context.Background(), nil, quiet(), &host{}, park); parked {
		t.Error("a guard with no live models parked")
	}
	unknown := quiet()
	unknown.Model = "missing"
	f := newFixture()
	cases := map[string]struct {
		step modelcall.Step
		h    *host
		m    *modelcall.Models
		why  bool
	}{
		"unknown model":  {unknown, &host{}, modelsOf(f), false},
		"live asked":     {withMode(quiet(), modelmode.Live), &host{}, modelsOf(f), false},
		"streamed":       {streamed(), &host{}, modelsOf(f), true},
		"not granted":    {ungranted(), &host{}, modelsOf(f), false},
		"budget refused": {quiet(), &host{refuse: true}, modelsOf(f), false},
		"start refused":  {quiet(), &host{}, brokenModels(), true},
	}
	for name, c := range cases {
		if _, parked := callback.Park(context.Background(), c.m, c.step, c.h, park); parked {
			t.Errorf("%s parked", name)
		}
		if got := len(c.h.emitted) > 0; got != c.why {
			t.Errorf("%s recorded why: %v, want %v", name, c.h.emitted, c.why)
		}
	}
	h := &host{}
	res, parked := callback.Park(context.Background(), modelsOf(f), quiet(), h, park)
	saved, ok := callback.Of(res)
	if !parked || !ok || saved.Response != responseOne || saved.Path != stepPath || h.emitted[0]["mode"] != "callback" {
		t.Errorf("a quiet step gave %+v %+v %v", res, saved, h.emitted)
	}
}

func withMode(step modelcall.Step, mode string) modelcall.Step {
	step.Mode = mode
	return step
}

func streamed() modelcall.Step {
	step := quiet()
	step.Stream = true
	return step
}

func ungranted() modelcall.Step {
	step := quiet()
	step.Connections = nil
	return step
}

func brokenModels() *modelcall.Models {
	return over(broken{})
}

func over(doer chat.Doer) *modelcall.Models {
	m := modelsOf(nil)
	m.Callers[connection] = openai.New("sk-test", doer)
	return m
}

// down is a Responses API that cannot be reached.
type down struct{}

func (down) Do(*http.Request) (*http.Response, error) { return nil, errors.New("dial tcp: refused") }

func TestFR58ADeliveredCallbackSettlesItsCostAndFailsTheStepOnABadAnswer(t *testing.T) {
	park := callback.Parking{RunID: firstRun, Attempt: 1}
	waiting, _ := callback.Park(context.Background(), modelsOf(newFixture()), quiet(), &host{}, park)
	cost := map[string]any{"tokensIn": 100}
	cases := map[string]struct {
		payload map[string]any
		h       *host
		want    string
	}{
		answeredAs: {
			map[string]any{keyOutcome: answeredAs, "output": map[string]any{"type": "x"}, "cost": cost},
			&host{},
			events.StatusDone,
		},
		"refused": {
			map[string]any{keyOutcome: "refused", "reason": "the background call ended failed"},
			&host{},
			events.StatusFailed,
		},
		"off shape": {
			map[string]any{keyOutcome: answeredAs, "output": map[string]any{}}, &host{invalid: true}, events.StatusFailed,
		},
	}
	for name, c := range cases {
		done := callback.Done(waiting, store.StepResult{Status: events.StatusDone, Output: c.payload}, c.h)
		if done.Status != c.want || len(c.h.settled) != 1 {
			t.Errorf("%s gave %+v, settled %v", name, done, c.h.settled)
		}
	}
	plain := store.StepResult{Status: events.StatusDone, Output: "kept"}
	if got := callback.Done(store.StepResult{}, plain, &host{}); got.Output != "kept" {
		t.Errorf("a step that did not park on a callback gave %+v", got)
	}
	if (callback.Provider{}).Own(plain) != nil {
		t.Error("a step that did not park on a callback was owned")
	}
}

func TestFR61CancelReachesOnlyResponsesItCanAndLogsARefusal(t *testing.T) {
	park := callback.Parking{RunID: firstRun, Attempt: 1}
	waiting, _ := callback.Park(context.Background(), modelsOf(newFixture()), quiet(), &host{}, park)
	logged := &recorded{}
	logger := slog.New(logged)
	(callback.Provider{}).Cancel(context.Background(), []store.StepResult{waiting}, logger)
	callback.Provider{Models: brokenModels()}.Cancel(context.Background(), []store.StepResult{waiting}, logger)
	elsewhere := modelsOf(nil)
	elsewhere.Callers[connection] = models.Caller(nil)
	callback.Provider{Models: elsewhere}.Cancel(context.Background(), []store.StepResult{waiting}, logger)
	if logged.count != 1 {
		t.Errorf("logged %d refusals, want 1", logged.count)
	}
	if _, err := (callback.Provider{}).Fetch(context.Background(), connection, responseOne); err == nil {
		t.Error("a guard with no live models fetched")
	}
	if _, err := (callback.Provider{Models: elsewhere}).Fetch(context.Background(), connection, responseOne); err == nil {
		t.Error("a connection with no background mode fetched")
	}
	checker := callback.Provider{Models: over(down{})}.Own(waiting)
	if _, err := checker.Check(context.Background(), wire.CheckRequest{}); err == nil {
		t.Error("a fetch that could not reach the provider gave no error")
	}
	refused, err := callback.Provider{Models: brokenModels()}.Own(waiting).Check(context.Background(), wire.CheckRequest{})
	if err != nil || !refused.Ready {
		t.Errorf("a fetch the provider refused gave %+v %v, want the step answered as failed", refused, err)
	}
}

type recorded struct {
	slog.Handler
	count int
}

func (r *recorded) Enabled(context.Context, slog.Level) bool  { return true }
func (r *recorded) Handle(context.Context, slog.Record) error { r.count++; return nil }
func (r *recorded) WithAttrs([]slog.Attr) slog.Handler        { return r }
func (r *recorded) WithGroup(string) slog.Handler             { return r }
