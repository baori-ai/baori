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

// ErrDuplicateAgent means two plan files declare one agent name.
var ErrDuplicateAgent = errors.New("two plan files declare one agent")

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
	compile func() (func([]byte) error, error)
	mu      sync.Mutex
	entries map[string]planEntry
}

// NewPlans returns an empty set over a directory; call Reload to fill it.
func NewPlans(root fs.FS, check func(*plan.Plan) error) *Plans {
	return &Plans{root: root, check: check, compile: plan.Validator, entries: map[string]planEntry{}}
}

// Reload reads every .json file in the directory again. What is on disk is what the guard serves: a file refused now
// replaces its earlier good version. Without a schema that compiles no plan is valid, so none stays loaded.
func (p *Plans) Reload() error {
	validate, err := p.compile()
	if err != nil {
		p.replace(map[string]planEntry{})
		return fmt.Errorf("loading the plans: %w", err)
	}
	files, err := fs.ReadDir(p.root, ".")
	if err != nil {
		return fmt.Errorf("reading the plans directory, run baori build first: %w", err)
	}
	entries := map[string]planEntry{}
	owners := map[string][]string{}
	for _, file := range files {
		if file.IsDir() || path.Ext(file.Name()) != ".json" {
			continue
		}
		entry := p.loadFile(file.Name(), validate)
		name := entry.agent.Agent
		owners[name] = append(owners[name], file.Name())
		if len(owners[name]) > 1 {
			entry = refusedEntry(name, fmt.Errorf("%w: %s and %s both declare the agent %s, keep one of them",
				ErrDuplicateAgent, strings.Join(owners[name][:len(owners[name])-1], ", "), file.Name(), name))
		}
		entries[name] = entry
	}
	p.replace(entries)
	return nil
}

func (p *Plans) replace(entries map[string]planEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.entries = entries
}

func refusedEntry(agent string, err error) planEntry {
	return planEntry{agent: Agent{Agent: agent, Refused: err.Error()}, err: err}
}

// loadFile is the one place a plan file is read, at start-up and on reload alike. The schema check reads the raw bytes,
// after the version check so a version keeps its own sentence, and before the rest of the decoding. A refused file is
// listed under the agent it declares, or under its file name when it declares none the contract allows.
func (p *Plans) loadFile(name string, validate func([]byte) error) planEntry {
	data, err := fs.ReadFile(p.root, name)
	if err != nil {
		return refusedEntry(strings.TrimSuffix(name, ".json"), fmt.Errorf("reading the plan %s: %w", name, err))
	}
	decoded, err := decodeChecked(data, validate)
	if err != nil {
		agent, declared := plan.DeclaredAgent(data)
		if !declared {
			agent = strings.TrimSuffix(name, ".json")
		}
		return refusedEntry(agent, fmt.Errorf("the plan %s: %w", name, err))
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

func decodeChecked(data []byte, validate func([]byte) error) (*plan.Plan, error) {
	if err := plan.CheckVersion(data); err != nil {
		return nil, err
	}
	if err := validate(data); err != nil {
		return nil, err
	}
	return plan.Decode(bytes.NewReader(data))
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
