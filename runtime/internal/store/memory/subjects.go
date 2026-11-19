package memory

import (
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// TagSubject records that a run touched a subject, once.
func (m *Store) TagSubject(runID, subject string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.record(runID); err != nil {
		return err
	}
	if !slices.Contains(m.subjects[subject], runID) {
		m.subjects[subject] = append(m.subjects[subject], runID)
	}
	return nil
}

// RunsAbout lists the runs tagged with a subject, oldest first.
func (m *Store) RunsAbout(subject string) ([]store.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	runs := []store.Run{}
	for _, id := range m.runOrder {
		if slices.Contains(m.subjects[subject], id) {
			runs = append(runs, store.CloneRun(m.runs[id].run))
		}
	}
	return runs, nil
}

// EraseContent removes the content of a run and keeps its outline.
func (m *Store) EraseContent(runID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, err := m.record(runID)
	if err != nil {
		return err
	}
	store.EraseRun(&record.run)
	for i := range record.steps {
		store.EraseStep(&record.steps[i])
	}
	for i := range record.events {
		store.EraseEvent(&record.events[i])
	}
	for _, op := range m.ops {
		if op.RunID == runID {
			store.EraseOperation(op)
		}
	}
	return nil
}
