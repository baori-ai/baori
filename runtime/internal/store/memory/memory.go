// Package memory is the store of fakes and tests: everything lives in this process and is gone when the guard stops.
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
	buckets   bucketBook
	cards     map[string][]store.Card
	subjects  map[string][]string
	leases    leaseBook
	controls  controlBook
	*SignIns
	*Console
}

// New returns an empty store.
func New() *Store {
	return &Store{
		SignIns:   NewSignIns(),
		Console:   NewConsole(),
		runs:      map[string]*runRecord{},
		ops:       map[string]*store.Operation{},
		claims:    map[string]string{},
		approvals: map[string]*store.Approval{},
		subjects:  map[string][]string{},
		repeats:   newRepeatBook(DefaultRepeats),
		buckets:   newBucketBook(DefaultBuckets),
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
	m.runs[run.ID] = &runRecord{run: store.CloneRun(run)}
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
	run.Origin = record.run.Origin
	record.run = store.CloneRun(run)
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
			runs = append(runs, store.CloneRun(run))
		}
	}
	return runs, nil
}

// PinnedRuns counts the runs that are not finished by the release they started on.
func (m *Store) PinnedRuns() (store.PinnedRuns, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	byRelease := map[string]store.PinnedRelease{}
	for _, record := range m.runs {
		run := record.run
		if !slices.Contains(store.Unfinished(), run.Status) {
			continue
		}
		one, known := byRelease[run.ReleaseDigest]
		if one.Digest = run.ReleaseDigest; !known || run.Created.Before(one.Oldest) {
			one.Oldest = run.Created
		}
		one.Runs++
		byRelease[run.ReleaseDigest] = one
	}
	return store.PinnedOf(slices.Collect(maps.Values(byRelease))), nil
}

// RunsOn lists the runs that are not finished and started on a release, by id.
func (m *Store) RunsOn(digest, after string, limit int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := []string{}
	for id, record := range m.runs {
		if id > after && record.run.ReleaseDigest == digest && slices.Contains(store.Unfinished(), record.run.Status) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(len(ids), limit)], nil
}

// SaveStep records a step's latest result at its path.
func (m *Store) SaveStep(runID, path string, r store.StepResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return err
	}
	saved := store.CloneStep(r)
	saved.Path = path
	m.leases.delivered(runID, saved)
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
		steps = append(steps, store.CloneStep(s))
	}
	return store.CloneRun(record.run), steps, nil
}

// Step returns one step result of a run by its path.
func (m *Store) Step(runID, path string) (store.StepResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return store.StepResult{}, err
	}
	at := slices.IndexFunc(record.steps, func(s store.StepResult) bool { return s.Path == path })
	if at < 0 {
		return store.StepResult{}, fmt.Errorf("step %s of run %s: %w", path, runID, store.ErrNotFound)
	}
	return store.CloneStep(record.steps[at]), nil
}

// AppendEvent gives an event the next seq of its run and records it.
func (m *Store) AppendEvent(runID string, e store.Event) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return 0, err
	}
	saved := store.CloneEvent(e)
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
		found = append(found, store.CloneEvent(e))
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

// Close lets the store go; the memory store holds nothing to release.
func (m *Store) Close() error {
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
