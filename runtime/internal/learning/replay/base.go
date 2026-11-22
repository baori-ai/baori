package replay

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	kfake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
	memstore "github.com/baori-ai/baori/runtime/internal/store/memory"
)

// ErrNoPlans marks a base with no plans to read an agent's plan from, as before the guard has loaded them.
var ErrNoPlans = errors.New("a replay reads its agent's plan from the guard, and the guard has loaded none")

// Base is what every trial's engine is made from beside its candidate: the guard's plans; the guard's engine options,
// of which a trial takes only the worker, the connections, the tools, the models, the spend, the clock, the logger and
// the loop settings, never the run database, the channels, the wakes, the checkpoints or the controls; and the guard's
// knowledge and memory stores, read through with the candidate in front, where every write of the trial stays.
type Base struct {
	Plans     func(agent string) (*plan.Plan, error)
	Engine    engine.Options
	Knowledge *knowledgestep.Store
	Memory    *memorystep.Store
}

// Runner is the engine runner of trials over the base.
func (b Base) Runner() EngineRunner {
	return EngineRunner{Plan: b.plan, Options: b.Options}
}

func (b Base) plan(_ context.Context, agent string) (*plan.Plan, error) {
	if b.Plans == nil {
		return nil, ErrNoPlans
	}
	return b.Plans(agent)
}

// Options gives the engine options of one trial: a run store of the trial's own, and the guard's knowledge and
// memory with the trial's candidate in place in front of them.
func (b Base) Options(ctx context.Context, t Trial) (engine.Options, error) {
	g := b.Engine
	options := engine.Options{
		Store: memstore.New(), Worker: g.Worker, Workers: g.Workers, Clock: g.Clock, Logger: g.Logger,
		Connections: g.Connections, Tools: g.Tools, Models: g.Models, Spend: g.Spend, Lanes: g.Lanes,
		PageSize: g.PageSize, Slices: g.Slices,
	}
	knowledge, err := b.knowledge(ctx, t)
	if err != nil {
		return engine.Options{}, err
	}
	memory, err := b.memory(ctx, t)
	if err != nil {
		return engine.Options{}, err
	}
	options.Knowledge, options.Memory = knowledge, memory
	return options, nil
}

func (b Base) knowledge(ctx context.Context, t Trial) (*knowledgestep.Store, error) {
	var back kwire.Driver = kfake.New()
	store := &knowledgestep.Store{Name: kfake.Name}
	if b.Knowledge != nil && b.Knowledge.Driver != nil {
		back = b.Knowledge.Driver
		store = &knowledgestep.Store{
			Name: b.Knowledge.Name, Folders: b.Knowledge.Folders, Key: b.Knowledge.Key, Meaning: b.Knowledge.Meaning,
			Shaping: b.Knowledge.Shaping,
		}
	}
	front := kfake.New()
	for _, document := range t.Candidate.Knowledge {
		if _, _, err := front.StoreDocument(ctx, t.Tenant, document); err != nil {
			return nil, fmt.Errorf("putting document %s of the candidate in place: %w", document.Document, err)
		}
	}
	store.Driver = knowledgeOverlay{back: back, front: front}
	return store, nil
}

func (b Base) memory(ctx context.Context, t Trial) (*memorystep.Store, error) {
	var back memwire.Driver = memfake.New()
	store := &memorystep.Store{Name: memfake.Name}
	if b.Memory != nil && b.Memory.Driver != nil {
		back = b.Memory.Driver
		store = &memorystep.Store{Name: b.Memory.Name, Key: b.Memory.Key, Sealer: b.Memory.Sealer, Real: b.Memory.Real}
	}
	overlay := newMemoryOverlay(back)
	for _, put := range t.Candidate.Memory {
		if err := overlay.place(ctx, put); err != nil {
			return nil, fmt.Errorf("putting a record of memory %s of the candidate in place: %w", put.Key.Memory, err)
		}
	}
	store.Driver = overlay
	return store, nil
}
