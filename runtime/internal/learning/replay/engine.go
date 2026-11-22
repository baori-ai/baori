package replay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ErrNoStore marks engine options with no store to keep the replayed run in.
var ErrNoStore = errors.New("a replay needs a store of its own to keep the replayed run in")

// EngineRunner runs a trial through a fresh engine. Whatever options it is given, the engine runs live with the
// trial's recorded answers as its only tool caller, so a tool call is answered from the records or refused and never
// reaches a live tool. Options gives the store the replayed run is kept in (one of its own, never the run database),
// the worker and the knowledge and memory with the trial's candidate in place.
type EngineRunner struct {
	Plan    func(ctx context.Context, agent string) (*plan.Plan, error)
	Options func(ctx context.Context, t Trial) (engine.Options, error)
}

var _ Runner = EngineRunner{}

// Run starts the case's input on its agent's plan, waits for the run to rest and gives its result; a run that did
// not complete gives its status instead, which differs from any output a case recorded.
func (r EngineRunner) Run(ctx context.Context, t Trial) (json.RawMessage, error) {
	p, err := r.Plan(ctx, t.Agent)
	if err != nil {
		return nil, fmt.Errorf("reading the plan of %s: %w", t.Agent, err)
	}
	options, err := r.Options(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("making the engine of a replay: %w", err)
	}
	if options.Store == nil {
		return nil, ErrNoStore
	}
	options.Mode, options.Connector = engine.ModeLive, t.Tools
	if options.Hub == nil {
		options.Hub = events.NewHub()
	}
	e := engine.New(options)
	defer e.Close()
	var input any
	if len(t.Case.Input) > 0 {
		if err := json.Unmarshal(t.Case.Input, &input); err != nil {
			return nil, fmt.Errorf("reading the input of run %s: %w", t.Case.Run, err)
		}
	}
	id, err := e.Start(engine.StartRequest{Plan: p, Input: input})
	if err != nil {
		return nil, fmt.Errorf("starting the replay of run %s: %w", t.Case.Run, err)
	}
	e.Wait()
	return resultOf(options.Store, id)
}

func resultOf(s store.Store, id string) (json.RawMessage, error) {
	run, _, err := s.LoadRun(id)
	if err != nil {
		return nil, fmt.Errorf("reading the replayed run: %w", err)
	}
	value := run.Result
	if run.Status != store.RunCompleted {
		value = map[string]string{"replayStatus": run.Status}
	}
	out, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("reading the result of the replayed run: %w", err)
	}
	return out, nil
}
