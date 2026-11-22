// Package cases keeps the good runs of an agent to replay a lesson against: a run is kept only when it ended well, by
// the owner's rule M-4 (it finished, passed its checks and no person stepped in), with its input, the answers its
// tools gave and its output. At most Most are kept per agent by one Keeper, the newest first as a scan reads them.
package cases

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Most is how many good cases of one agent a Keeper keeps.
const Most = 20

// Keeper keeps good runs in a CaseStore; it is the signals scan's Keeper.
type Keeper struct {
	Store learning.CaseStore
	Limit int
	mu    sync.Mutex
	kept  map[string]int
}

var _ signals.Keeper = (*Keeper)(nil)

func rowOf(run store.Run) store.RunRow {
	return store.RunRow{ID: run.ID, Agent: run.Agent, Status: run.Status, Created: run.Created}
}

func raw(value any) (json.RawMessage, error) {
	if value == nil {
		return json.RawMessage(`null`), nil
	}
	return json.Marshal(value)
}

// Answer is one recorded tool answer of a kept case, in the order the run called its tools: the pinned tool name, its
// connection, the input it was given and its output. A replay answers each call from these and refuses any other.
type Answer struct {
	Tool       string          `json:"tool"`
	Connection string          `json:"connection,omitempty"`
	Input      json.RawMessage `json:"input,omitempty"`
	Output     json.RawMessage `json:"output"`
}

// toolSteps gives every tool step of a run's plan by its plan path, none when the plan is not readable.
func toolSteps(raw []byte) map[string]*plan.Step {
	found := map[string]*plan.Step{}
	decoded, err := plan.Decode(bytes.NewReader(raw))
	if len(raw) == 0 || err != nil {
		return found
	}
	plan.Walk(decoded, func(path string, step *plan.Step) {
		if step.Kind == plan.KindTool {
			found[path] = step
		}
	})
	return found
}

// answersOf lists the answers of a run's tool steps in the order the run gave them.
func answersOf(run store.Run, steps []store.StepResult) ([]Answer, error) {
	tools := toolSteps(run.Plan)
	answers := []Answer{}
	for _, step := range steps {
		found, isTool := tools[plan.StepPathOf(step.Path)]
		if !isTool || step.Output == nil {
			continue
		}
		output, err := raw(step.Output)
		if err != nil {
			return nil, err
		}
		answer := Answer{Tool: found.Tool, Connection: found.Connection, Output: output}
		if step.Input != nil {
			if answer.Input, err = raw(step.Input); err != nil {
				return nil, err
			}
		}
		answers = append(answers, answer)
	}
	return answers, nil
}

// Build makes the case of a run that ended well: its input, the answers of its tool steps as a list of Answer, and
// its output. It says false for a run that did not end well.
func Build(run store.Run, steps []store.StepResult) (learning.Case, bool, error) {
	if !signals.EndedWell(rowOf(run), run, steps) {
		return learning.Case{}, false, nil
	}
	answers, err := answersOf(run, steps)
	if err != nil {
		return learning.Case{}, false, fmt.Errorf("writing the answers of the case of run %s: %w", run.ID, err)
	}
	made := learning.Case{Agent: run.Agent, Run: run.ID, Sort: learning.SortKept}
	for _, part := range []struct {
		into  *json.RawMessage
		value any
	}{{&made.Input, run.Input}, {&made.Answers, answers}, {&made.Output, run.Result}} {
		if *part.into, err = raw(part.value); err != nil {
			return learning.Case{}, false, fmt.Errorf("writing a part of the case of run %s: %w", run.ID, err)
		}
	}
	return made, true, nil
}

func (k *Keeper) room(agent string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.kept == nil {
		k.kept = map[string]int{}
	}
	most := k.Limit
	if most <= 0 {
		most = Most
	}
	if k.kept[agent] >= most {
		return false
	}
	k.kept[agent]++
	return true
}

// Keep keeps the run as a good case when it ended well and the agent has room for another.
func (k *Keeper) Keep(ctx context.Context, tenant, agent string, run store.Run, steps []store.StepResult) error {
	made, ok, err := Build(run, steps)
	if err != nil || !ok || !k.room(agent) {
		return err
	}
	made.Agent = agent
	return k.Store.Keep(ctx, tenant, made)
}
