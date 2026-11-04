package server

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrUnknownAgent means no plan was loaded for an agent.
var ErrUnknownAgent = errors.New("no plan is loaded for this agent")

// Agent is one plan the guard has loaded. A plan the guard will not run is listed with the sentence that says why.
type Agent struct {
	Agent   string `json:"agent"`
	Version string `json:"version,omitempty"`
	Title   string `json:"title,omitempty"`
	Refused string `json:"refused,omitempty"`
}

type planEntry struct {
	agent Agent
	plan  *plan.Plan
	err   error
}

// Plans is the set of plans loaded from a directory, and it reloads on request.
type Plans struct {
	root    fs.FS
	check   func(*plan.Plan) error
	mu      sync.Mutex
	entries map[string]planEntry
}

// NewPlans returns an empty set over a directory; call Reload to fill it.
func NewPlans(root fs.FS, check func(*plan.Plan) error) *Plans {
	return &Plans{root: root, check: check, entries: map[string]planEntry{}}
}

// Reload reads every .json file in the directory again.
func (p *Plans) Reload() error {
	files, err := fs.ReadDir(p.root, ".")
	if err != nil {
		return fmt.Errorf("reading the plans directory, run baori build first: %w", err)
	}
	entries := map[string]planEntry{}
	for _, file := range files {
		if file.IsDir() || path.Ext(file.Name()) != ".json" {
			continue
		}
		entry := p.loadFile(file.Name())
		entries[entry.agent.Agent] = entry
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = entries
	return nil
}

func (p *Plans) loadFile(name string) planEntry {
	refused := func(err error) planEntry {
		agent := Agent{Agent: strings.TrimSuffix(name, ".json"), Refused: err.Error()}
		return planEntry{agent: agent, err: err}
	}
	data, err := fs.ReadFile(p.root, name)
	if err != nil {
		return refused(fmt.Errorf("reading the plan %s: %w", name, err))
	}
	decoded, err := plan.Decode(bytes.NewReader(data))
	if err != nil {
		return refused(fmt.Errorf("the plan %s: %w", name, err))
	}
	entry := planEntry{
		plan:  decoded,
		agent: Agent{Agent: decoded.Agent, Version: decoded.Version, Title: decoded.Title},
	}
	if err := p.check(decoded); err != nil {
		entry.err = err
		entry.agent.Refused = err.Error()
	}
	return entry
}

// Agents lists the loaded plans by name.
func (p *Plans) Agents() []Agent {
	p.mu.Lock()
	defer p.mu.Unlock()
	agents := make([]Agent, 0, len(p.entries))
	for _, entry := range p.entries {
		agents = append(agents, entry.agent)
	}
	slices.SortFunc(agents, func(a, b Agent) int { return strings.Compare(a.Agent, b.Agent) })
	return agents
}

// Lookup gives an agent's plan, or the sentence that says why it cannot run.
func (p *Plans) Lookup(agent string) (*plan.Plan, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[agent]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownAgent, agent)
	}
	return entry.plan, entry.err
}
