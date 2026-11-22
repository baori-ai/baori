// Package tools registers Momo's five built-in tools of the baori connection for the agent momo only: runs.signals,
// runs.cases, fleet.map and agent.numbers read, and lessons.propose writes a proposal. Each is reached through the
// ordinary tool path and runs for the tenant of the calling run, so a read never leaves its business. Runs are read
// only through learning.RunSource; no tool reads or writes a connected document.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/builtin"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/fleet"
	"github.com/baori-ai/baori/runtime/internal/learning/lessons"
	"github.com/baori-ai/baori/runtime/internal/learning/signals"
)

// Momo is the one agent these tools are offered to.
const Momo = "momo"

// Deps is what the tools read through.
type Deps struct {
	Scanner  *signals.Scanner
	Cases    learning.CaseStore
	Lessons  learning.LessonStore
	Proposer *lessons.Proposer
	Reviewer fleet.Reviewer
	Open     fleet.OpenSource
	Profiles fleet.ProfileSource
	// Settings gives the learning settings of a tenant.
	Settings func(ctx context.Context, tenant string) learning.Settings
	// Capacity gives how many pages of runs the budget of an agent stands for in a week.
	Capacity func(ctx context.Context, tenant, agent string) int
	Clock    func() time.Time
}

func decode(raw json.RawMessage, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("the input of the tool is not what it takes: %w", err)
	}
	return nil
}

// Register adds the five tools to the registry.
func Register(r *builtin.Registry, d Deps) error {
	for _, t := range []builtin.Tool{
		tool("runs.signals", builtin.AccessRead, "Scan an agent's new runs and give its weekly numbers and issues.",
			signalsIn, signalsOut, d.signals),
		tool("runs.cases", builtin.AccessRead, "Give an agent's kept good runs.", casesIn, casesOut, d.cases),
		tool("fleet.map", builtin.AccessRead, "Give the agents, what each lesson matches and the fleet review.",
			mapIn, mapOut, d.fleetMap),
		tool("agent.numbers", builtin.AccessRead, "Give an agent's last weekly rows.", numbersIn, numbersOut, d.numbers),
		tool("lessons.propose", builtin.AccessWrite, "Propose a lesson; refused when it names a person or widens.",
			proposeIn, proposeOut, d.propose),
	} {
		if err := r.Register(t); err != nil {
			return err
		}
	}
	return nil
}

func tool(name, access, description, input, output string, run builtin.Func) builtin.Tool {
	return builtin.Tool{
		Name: name, Access: access, Description: description, Agents: []string{Momo},
		Input: json.RawMessage(input), Output: json.RawMessage(output), Run: run,
	}
}
