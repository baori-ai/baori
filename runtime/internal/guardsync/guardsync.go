// Package guardsync is how a fakes guard reads a connection source: each source tool runs on the current worker, as a
// tool step calls its tool on fakes, so the guard reads no key and reaches no far side for it (RL-bf60).
package guardsync

import (
	"context"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/syncs"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/worker"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// ErrNoWorker stops a fakes sync of a connection source while the guard has no current worker to call its tools on.
var ErrNoWorker = errors.New("the guard has no worker to call the fake tools on yet. Start it with baori dev, then " +
	"sync again")

// ToolRunner is the one worker call a fakes sync makes: run a tool and give its answer.
type ToolRunner interface {
	Execute(ctx context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error)
}

// DialWorker is the worker client at an address.
func DialWorker(address string) ToolRunner {
	return worker.New(address)
}

// WorkerSource calls a fakes guard's connection source tools through the current worker: each call runs in its own
// sealed child, the project's Tool.fake of the tool answers first, then the fake of its connector package.
type WorkerSource struct {
	// Plans name each set's knowledge step; nil until the guard has loaded its plans.
	Plans *server.Plans
	// Service is told the guard's workers once its engine is built.
	Service *syncs.Service
	// Dial reaches the worker at an address.
	Dial func(address string) ToolRunner
}

// current is the address of the worker new runs start on.
func (w *WorkerSource) current() (string, error) {
	if w.Service == nil || w.Service.Workers == nil {
		return "", ErrNoWorker
	}
	statuses, err := w.Service.Workers()
	if err != nil {
		return "", fmt.Errorf("the guard could not list its workers: %w", err)
	}
	for _, status := range statuses {
		if status.Current {
			return status.Address, nil
		}
	}
	return "", ErrNoWorker
}

// SetCaller is the worker source bound to one set: the worker runs each tool for the set's knowledge step, which
// refuses a tool of a connection the set does not read.
type SetCaller struct {
	Source *WorkerSource
	Set    string
}

// Call runs one source tool, <connection>/<tool>, on the current worker and gives its answer.
func (c SetCaller) Call(ctx context.Context, grant string, input map[string]any) (any, error) {
	if c.Source.Plans == nil {
		return nil, ErrNoWorker
	}
	found := KnowledgeStepOf(c.Source.Plans, c.Set)
	if found.Step == nil {
		return nil, fmt.Errorf("no loaded agent searches the knowledge set %s, so %s cannot be called for it. Build "+
			"the agent that searches it, then sync again", c.Set, grant)
	}
	address, err := c.Source.current()
	if err != nil {
		return nil, err
	}
	answer, err := c.Source.Dial(address).Execute(ctx, workerwire.ExecuteRequest{
		Agent: found.Agent, Path: found.Path, Input: map[string]any{"tool": grant, "input": input},
		Context: map[string]any{}, Attempt: 1,
	})
	if err != nil {
		return nil, err
	}
	return answer.Output, nil
}

// Found is the first knowledge step that searches a set: its agent, its path and the step.
type Found struct {
	Agent string
	Path  string
	Step  *plan.Step
}

// KnowledgeStepOf finds the first knowledge step a loaded plan searches a set with.
func KnowledgeStepOf(plans *server.Plans, name string) Found {
	var found Found
	for _, agent := range plans.Agents() {
		loaded, err := plans.Lookup(agent.Agent)
		if err != nil {
			continue
		}
		plan.Walk(loaded, func(path string, step *plan.Step) {
			if step.Kind == plan.KindKnowledge && step.Set == name && found.Step == nil {
				found = Found{Agent: loaded.Agent, Path: path, Step: step}
			}
		})
	}
	return found
}
