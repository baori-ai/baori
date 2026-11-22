// Package signalstest holds the run sources the learner's tests read through: Runs keeps runs in memory and pages
// them as the run search does, newest first with a cursor, and Synthetic makes the runs of many agents on the fly, so
// a scale test needs no memory for hundreds of thousands of runs. Both count what they were asked, so a test can say a
// scan read each page once.
package signalstest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Spec is one run for a test to hold.
type Spec struct {
	ID       string
	Tenant   string
	Status   string
	Code     string
	Created  time.Time
	Finished time.Time
	Cost     float64
	Input    any
	Result   any
	Actor    string
	Plan     json.RawMessage
	Steps    []store.StepResult
}

// PlanOf is the plan of an agent with the steps given, as a run keeps it.
func PlanOf(agent string, steps ...plan.Step) json.RawMessage {
	data, _ := json.Marshal(plan.Plan{Plan: plan.Version, Agent: agent, Version: "1", Steps: steps})
	return data
}

// Counts is how often a source was asked.
type Counts struct {
	Pages   int
	Loads   int
	Cursors []string
}

// Runs is a learning.RunSource over runs kept in memory.
type Runs struct {
	mu     sync.Mutex
	agents map[string][]Spec
	Counts Counts
}

var _ learning.RunSource = (*Runs)(nil)

// New gives an empty source.
func New() *Runs {
	return &Runs{agents: map[string][]Spec{}}
}

// Add keeps a run of an agent.
func (r *Runs) Add(agent string, s Spec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents[agent] = append(r.agents[agent], s)
	slices.SortStableFunc(r.agents[agent], func(a, b Spec) int { return b.Created.Compare(a.Created) })
}

// Finished gives one page of an agent's runs created since a time, newest first.
func (r *Runs) Finished(_ context.Context, agent string, since time.Time, cursor string) (store.RunPage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Counts.Pages++
	r.Counts.Cursors = append(r.Counts.Cursors, cursor)
	from, _ := strconv.Atoi(cursor)
	matching := []Spec{}
	for _, s := range r.agents[agent] {
		if !s.Created.Before(since) {
			matching = append(matching, s)
		}
	}
	end := min(from+learning.RunPage, len(matching))
	page := store.RunPage{Runs: []store.RunRow{}}
	for _, s := range matching[min(from, end):end] {
		page.Runs = append(page.Runs, store.RunRow{
			ID: s.ID, Agent: agent, Status: s.Status, ErrorCode: s.Code,
			Created: s.Created, Finished: s.Finished, Cost: store.RunCost{Amount: s.Cost, Called: s.Cost > 0},
		})
	}
	if end < len(matching) {
		page.Next = strconv.Itoa(end)
	}
	return page, nil
}

// Load gives a run and its steps.
func (r *Runs) Load(_ context.Context, id string) (store.Run, []store.StepResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Counts.Loads++
	for agent, list := range r.agents {
		for _, s := range list {
			if s.ID == id {
				return store.Run{
					ID: id, Agent: agent, Tenant: s.Tenant, Status: s.Status, Input: s.Input,
					Result: s.Result, Plan: s.Plan, Created: s.Created, Actor: actorOf(s.Actor),
				}, s.Steps, nil
			}
		}
	}
	return store.Run{}, nil, fmt.Errorf("no run %s", id)
}

// Codes gives no codes.
func (r *Runs) Codes(context.Context, []string) ([]store.CodeCount, error) {
	return nil, nil
}
