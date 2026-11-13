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
			runs = append(runs, cloneRun(m.runs[id].run))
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
	record.run.Input, record.run.Result = nil, nil
	for i := range record.steps {
		step := &record.steps[i]
		step.Input, step.Output, step.Error, step.Binding, step.Answered = nil, nil, "", nil, nil
	}
	for i := range record.events {
		e := &record.events[i]
		e.Input, e.Output, e.Result, e.Value = nil, nil, nil, nil
		e.Error, e.Message, e.Content, e.Delta = "", "", "", ""
	}
	return nil
}
