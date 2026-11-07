package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	Module  string `json:"module,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Refused string `json:"refused,omitempty"`
}

type planEntry struct {
	agent Agent
	plan  *plan.Plan
	raw   []byte
	err   error
}

// Plans is the set of plans loaded from a directory, and it reloads on request.
type Plans struct {
	root    fs.FS
	check   func(*plan.Plan) error
	ready   func() error
	mu      sync.Mutex
	entries map[string]planEntry
}

// NewPlans returns an empty set over a directory; call Reload to fill it.
func NewPlans(root fs.FS, check func(*plan.Plan) error) *Plans {
	return &Plans{root: root, check: check, ready: plan.SchemaCompiles, entries: map[string]planEntry{}}
}

// Reload reads every .json file in the directory again. What is on disk is what the guard serves: a file refused now
// replaces its earlier good version. Without a schema that compiles no plan is valid, so none stays loaded.
func (p *Plans) Reload() error {
	if err := p.ready(); err != nil {
		p.replace(map[string]planEntry{})
		return fmt.Errorf("loading the plans: %w", err)
	}
	entries, err := p.read()
	if err != nil {
		return err
	}
	p.replace(entries)
	return nil
}

// read reads every plan file, without changing what the guard serves.
func (p *Plans) read() (map[string]planEntry, error) {
	files, err := fs.ReadDir(p.root, ".")
	if err != nil {
		return nil, fmt.Errorf("reading the plans directory, run baori build first: %w", err)
	}
	entries := map[string]planEntry{}
	owners := map[string][]string{}
	for _, file := range files {
		if file.IsDir() || path.Ext(file.Name()) != ".json" || strings.HasPrefix(file.Name(), ".") {
			continue
		}
		entry := p.loadFile(file.Name())
		name := entry.agent.Agent
		owners[name] = append(owners[name], file.Name())
		if len(owners[name]) > 1 {
			entry = refusedEntry(name, fmt.Errorf("%w: %s and %s both declare the agent %s, keep one of them",
				ErrDuplicateAgent, strings.Join(owners[name][:len(owners[name])-1], ", "), file.Name(), name))
		}
		entries[name] = entry
	}
	return entries, nil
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
func (p *Plans) loadFile(name string) planEntry {
	data, err := fs.ReadFile(p.root, name)
	if err != nil {
		return refusedEntry(strings.TrimSuffix(name, ".json"), fmt.Errorf("reading the plan %s: %w", name, err))
	}
	decoded, err := decodeChecked(data)
	if err != nil {
		agent, declared := plan.DeclaredAgent(data)
		if !declared {
			agent = strings.TrimSuffix(name, ".json")
		}
		entry := refusedEntry(agent, fmt.Errorf("the plan %s: %w", name, err))
		entry.raw = data
		entry.agent.Digest = digestOf(data)
		return entry
	}
	entry := planEntry{
		plan: decoded,
		raw:  data,
		agent: Agent{
			Agent: decoded.Agent, Version: decoded.Version, Title: decoded.Title, Module: decoded.Module,
			Digest: digestOf(data),
		},
	}
	if err := p.check(decoded); err != nil {
		entry.err = err
		entry.agent.Refused = err.Error()
	}
	return entry
}

func decodeChecked(data []byte) (*plan.Plan, error) {
	if err := plan.CheckVersion(data); err != nil {
		return nil, err
	}
	if err := plan.Validate(data); err != nil {
		return nil, err
	}
	return plan.Decode(bytes.NewReader(data))
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Entry gives what was loaded for an agent: its line in the list, and the plan file's bytes as they were read.
func (p *Plans) Entry(agent string) (Agent, []byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.entries[agent]
	return entry.agent, entry.raw, ok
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
