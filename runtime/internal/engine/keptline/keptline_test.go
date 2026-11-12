package keptline_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/hidden"
	"github.com/baori-ai/baori/runtime/internal/engine/keptline"
	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const (
	notes    = "customer-notes"
	customer = "customer"
	c42      = "c-42"
	topic    = "lastTopic"
	agent    = "refund"
)

const notesShape = `{"type":"object","properties":{"lastTopic":{"type":"string"}}}`

var errDown = errors.New("the worker is down")

type seen struct {
	names   []string
	values  []map[string]any
	reports []wire.ReportRequest
	tags    []string
	failed  []error
	parts   []string
	logs    bytes.Buffer
}

type answers struct {
	mapped    map[string]wire.MapResponse
	mapErr    map[string]error
	fake      any
	fakeErr   error
	reportErr error
	tagErr    error
}

func newKey(t *testing.T) []byte {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func hostFor(step *plan.Step, grants *plan.Plan, given *answers, got *seen) keptline.Host {
	return keptline.Host{
		Step: step, Path: step.ID, Plan: grants, Agent: agent, Version: "1", RunID: "run_1",
		Scope:  scope.New(map[string]any{"body": "hi"}, []string{"input.body"}),
		Ref:    &events.StepRef{ID: step.ID, Path: step.ID, Kind: step.Kind},
		Hidden: hidden.New(&plan.Plan{}, nil, nil), Logger: slog.New(slog.NewTextHandler(&got.logs, nil)),
		Now: func() time.Time { return time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC) },
		Map: func(_ context.Context, req wire.MapRequest) (wire.MapResponse, error) {
			got.parts = append(got.parts, req.Part)
			return given.mapped[req.Part], given.mapErr[req.Part]
		},
		Fake: func(context.Context, wire.FakeRequest) (wire.FakeResponse, error) {
			return wire.FakeResponse{Output: given.fake}, given.fakeErr
		},
		Report: func(_ context.Context, req wire.ReportRequest) (wire.ReportResponse, error) {
			got.reports = append(got.reports, req)
			return wire.ReportResponse{}, given.reportErr
		},
		Retry: func(ctx context.Context, attempt keptline.Attempt) store.StepResult {
			res, err := attempt(ctx)
			if err != nil {
				return store.StepResult{Status: events.StatusFailed, Error: err.Error()}
			}
			return res
		},
		Refuse: func(err error) store.StepResult {
			return store.StepResult{Status: events.StatusFailed, Error: err.Error()}
		},
		Emit: func(name string, value map[string]any) {
			got.names, got.values = append(got.names, name), append(got.values, value)
		},
		TagSubject: func(_, subject string) error {
			got.tags = append(got.tags, subject)
			return given.tagErr
		},
		Fail: func(err error) { got.failed = append(got.failed, err) },
	}
}

func memoryStep(verb string) *plan.Step {
	return &plan.Step{
		ID: notes, Kind: plan.KindMemory, Memory: notes, Verb: verb, SubjectKind: customer,
		Shape: json.RawMessage(notesShape),
	}
}

func granted(grants ...string) *plan.Plan {
	return &plan.Plan{Agent: agent, Memory: grants, Knowledge: grants}
}

func failedWith(t *testing.T, res store.StepResult, want string) {
	t.Helper()
	if res.Status != events.StatusFailed || !strings.Contains(res.Error, want) {
		t.Fatalf("want a failure naming %q, got %s: %s", want, res.Status, res.Error)
	}
}
