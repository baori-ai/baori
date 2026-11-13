// Package memory is the first store: everything lives in this process and is gone when the guard stops.
package memory

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/store"
)

type runRecord struct {
	run    store.Run
	steps  []store.StepResult
	events []store.Event
}

// Store keeps runs, operations, approvals and the outbox in maps behind one mutex.
type Store struct {
	mu        sync.Mutex
	runs      map[string]*runRecord
	runOrder  []string
	ops       map[string]*store.Operation
	opOrder   []string
	claims    map[string]string
	approvals map[string]*store.Approval
	apOrder   []string
	outbox    []store.Message
	repeats   repeatBook
	cards     map[string][]store.Card
	subjects  map[string][]string
}

// New returns an empty store.
func New() *Store {
	return &Store{
		runs:      map[string]*runRecord{},
		ops:       map[string]*store.Operation{},
		claims:    map[string]string{},
		approvals: map[string]*store.Approval{},
		subjects:  map[string][]string{},
		repeats:   newRepeatBook(DefaultRepeats),
		cards:     map[string][]store.Card{},
	}
}

// CreateRun records a new run.
func (m *Store) CreateRun(run store.Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[run.ID]; ok {
		return fmt.Errorf("run %s: %w", run.ID, store.ErrExists)
	}
	m.runs[run.ID] = &runRecord{run: cloneRun(run)}
	m.runOrder = append(m.runOrder, run.ID)
	return nil
}

// UpdateRun replaces a run's record.
func (m *Store) UpdateRun(run store.Run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(run.ID)
	if err != nil {
		return err
	}
	record.run = cloneRun(run)
	return nil
}

// Runs lists the runs with a status, oldest first; an empty status lists them all.
func (m *Store) Runs(status string) ([]store.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	runs := []store.Run{}
	for _, id := range m.runOrder {
		run := m.runs[id].run
		if status == "" || run.Status == status {
			runs = append(runs, cloneRun(run))
		}
	}
	return runs, nil
}

// SaveStep records a step's latest result at its path.
func (m *Store) SaveStep(runID, path string, r store.StepResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return err
	}
	saved := cloneStep(r)
	saved.Path = path
	at := slices.IndexFunc(record.steps, func(s store.StepResult) bool { return s.Path == path })
	if at < 0 {
		record.steps = append(record.steps, saved)
		return nil
	}
	record.steps[at] = saved
	return nil
}

// LoadRun returns a run and its step results, in the order they were first saved.
func (m *Store) LoadRun(runID string) (store.Run, []store.StepResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return store.Run{}, nil, err
	}
	steps := make([]store.StepResult, 0, len(record.steps))
	for _, s := range record.steps {
		steps = append(steps, cloneStep(s))
	}
	return cloneRun(record.run), steps, nil
}

// AppendEvent gives an event the next seq of its run and records it.
func (m *Store) AppendEvent(runID string, e store.Event) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return 0, err
	}
	saved := cloneEvent(e)
	saved.Seq = len(record.events) + 1
	record.events = append(record.events, saved)
	return saved.Seq, nil
}

// Events returns a run's events from a seq on, that seq included.
func (m *Store) Events(runID string, from int) ([]store.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return nil, err
	}
	start := min(max(from-1, 0), len(record.events))
	found := make([]store.Event, 0, len(record.events)-start)
	for _, e := range record.events[start:] {
		found = append(found, cloneEvent(e))
	}
	return found, nil
}

// SaveOutbox appends a message to the outbox.
func (m *Store) SaveOutbox(message store.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.outbox = append(m.outbox, message)
	return nil
}

// Outbox returns every message, oldest first.
func (m *Store) Outbox() ([]store.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]store.Message{}, m.outbox...), nil
}

func (m *Store) record(runID string) (*runRecord, error) {
	record, ok := m.runs[runID]
	if !ok {
		return nil, fmt.Errorf("run %s: %w", runID, store.ErrNotFound)
	}
	return record, nil
}

func cloneRun(run store.Run) store.Run {
	copied := run
	copied.Input = clone(run.Input)
	copied.Result = clone(run.Result)
	copied.Plan = slices.Clone(run.Plan)
	return copied
}

func cloneStep(step store.StepResult) store.StepResult {
	copied := step
	copied.Input = clone(step.Input)
	copied.Output = clone(step.Output)
	if step.Binding != nil {
		binding := *step.Binding
		binding.Input = cloneMap(step.Binding.Input)
		copied.Binding = &binding
	}
	if step.Answered != nil {
		answered := cloneApproval(*step.Answered)
		copied.Answered = &answered
	}
	return copied
}

func cloneEvent(e store.Event) store.Event {
	copied := e
	copied.Input = clone(e.Input)
	copied.Output = clone(e.Output)
	copied.Result = clone(e.Result)
	copied.Value = cloneMap(e.Value)
	copied.Reads = slices.Clone(e.Reads)
	return copied
}

func clone(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneMap(typed)
	case []any:
		copied := make([]any, len(typed))
		for i, item := range typed {
			copied[i] = clone(item)
		}
		return copied
	default:
		return value
	}
}

func cloneMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	copied := maps.Clone(value)
	for name, item := range value {
		copied[name] = clone(item)
	}
	return copied
}
