// Package workertest holds a stub worker: scripted per step path, recording every call. It is the engine's boundary
// fake, used directly as a Worker or over HTTP through Handler.
package workertest

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// The endpoints a call is recorded under.
const (
	EndpointMap       = "/map"
	EndpointExecute   = "/execute"
	EndpointCondition = "/condition"
	EndpointOutput    = "/output"
	EndpointFake      = "/fake"
	EndpointReconcile = "/reconcile"
	EndpointCheck     = "/check"
	EndpointReport    = "/report"
)

// Call is one recorded request.
type Call struct {
	Endpoint    string
	Path        string
	Attempt     int
	OperationID string
	Input       any
	Raw         json.RawMessage
	// base is the held context the call named, laid into Raw when the calls are read.
	base map[string]any
}

// Script answers the calls for one step path; a field left empty gives the default answer.
type Script struct {
	Map       func(wire.MapRequest) (wire.MapResponse, error)
	Execute   func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error)
	Condition func(wire.ConditionRequest) (wire.ConditionResponse, error)
	Output    func(wire.OutputRequest) (wire.OutputResponse, error)
	Fake      func(wire.FakeRequest) (wire.FakeResponse, error)
	Reconcile func(wire.ReconcileRequest) (wire.ReconcileResponse, error)
	Check     func(wire.CheckRequest) (wire.CheckResponse, error)
}

// Stub is the stub worker.
type Stub struct {
	mu      sync.Mutex
	scripts map[string]Script
	calls   []Call
	// held is the contexts the stub holds by run and digest; holds and unknown count gives and misses.
	held     held
	holds    int
	unknown  int
	received int64
}

// New returns a stub with no scripts.
func New() *Stub {
	return &Stub{scripts: map[string]Script{}}
}

// On sets the script for a step path.
func (s *Stub) On(path string, script Script) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scripts[path] = script
}

// Calls returns every recorded call, oldest first.
func (s *Stub) Calls() []Call {
	s.mu.Lock()
	calls := append([]Call{}, s.calls...)
	s.mu.Unlock()
	for i := range calls {
		if calls[i].base != nil {
			calls[i].Raw, calls[i].base = fullRaw(calls[i].Raw, calls[i].base), nil
		}
	}
	return calls
}

// CallsTo returns the recorded calls to one endpoint for one path.
func (s *Stub) CallsTo(endpoint, path string) []Call {
	found := []Call{}
	for _, call := range s.Calls() {
		if call.Endpoint == endpoint && call.Path == path {
			found = append(found, call)
		}
	}
	return found
}

func (s *Stub) record(call Call, request any) Script {
	raw, err := json.Marshal(request)
	if err == nil {
		call.Raw = raw
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
	return s.scripts[call.Path]
}

// Map answers /map.
func (s *Stub) Map(_ context.Context, req wire.MapRequest) (wire.MapResponse, error) {
	full, base, err := s.joined(req.Held, req.Context)
	if err != nil {
		return wire.MapResponse{}, err
	}
	script := s.record(Call{Endpoint: EndpointMap, Path: req.Path, base: base}, req)
	req.Context, req.Held = full, nil
	if script.Map == nil {
		return wire.MapResponse{}, nil
	}
	return script.Map(req)
}

// Execute answers /execute.
func (s *Stub) Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	full, base, err := s.joined(req.Held, req.Context)
	if err != nil {
		return wire.ExecuteResponse{}, err
	}
	call := Call{
		Endpoint: EndpointExecute, Path: req.Path, Attempt: req.Attempt,
		OperationID: req.OperationID, Input: req.Input, base: base,
	}
	script := s.record(call, req)
	req.Context, req.Held = full, nil
	if script.Execute == nil {
		return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
	}
	return script.Execute(ctx, req)
}

// Condition answers /condition; the default is true.
func (s *Stub) Condition(_ context.Context, req wire.ConditionRequest) (wire.ConditionResponse, error) {
	full, base, err := s.joined(req.Held, req.Context)
	if err != nil {
		return wire.ConditionResponse{}, err
	}
	script := s.record(Call{Endpoint: EndpointCondition, Path: req.Path, base: base}, req)
	req.Context, req.Held = full, nil
	if script.Condition == nil {
		return wire.ConditionResponse{Result: true}, nil
	}
	return script.Condition(req)
}

// Output answers /output.
func (s *Stub) Output(_ context.Context, req wire.OutputRequest) (wire.OutputResponse, error) {
	full, base, err := s.joined(req.Held, req.Context)
	if err != nil {
		return wire.OutputResponse{}, err
	}
	script := s.record(Call{Endpoint: EndpointOutput, Path: req.Path, base: base}, req)
	req.Context, req.Held = full, nil
	if script.Output == nil {
		return wire.OutputResponse{}, nil
	}
	return script.Output(req)
}

// Fake answers /fake.
func (s *Stub) Fake(_ context.Context, req wire.FakeRequest) (wire.FakeResponse, error) {
	script := s.record(Call{Endpoint: EndpointFake, Path: req.Path, Input: req.Input}, req)
	if script.Fake == nil {
		return wire.FakeResponse{}, nil
	}
	return script.Fake(req)
}

// Reconcile answers /reconcile; the default is that the outcome is still unknown.
func (s *Stub) Reconcile(_ context.Context, req wire.ReconcileRequest) (wire.ReconcileResponse, error) {
	call := Call{Endpoint: EndpointReconcile, Path: req.Path, OperationID: req.OperationID}
	script := s.record(call, req)
	if script.Reconcile == nil {
		return wire.ReconcileResponse{Outcome: "unknown"}, nil
	}
	return script.Reconcile(req)
}

// Check answers /check; the default is that the job is not ready.
func (s *Stub) Check(_ context.Context, req wire.CheckRequest) (wire.CheckResponse, error) {
	script := s.record(Call{Endpoint: EndpointCheck, Path: req.Path}, req)
	if script.Check == nil {
		return wire.CheckResponse{}, nil
	}
	return script.Check(req)
}

// Report records /report and acknowledges it.
func (s *Stub) Report(_ context.Context, req wire.ReportRequest) (wire.ReportResponse, error) {
	s.record(Call{Endpoint: EndpointReport, Path: req.Path}, req)
	return wire.ReportResponse{}, nil
}
