package memory

import (
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// controlBook holds the control state and its record.
type controlBook struct {
	state   store.ControlState
	records []store.ControlRecord
}

// Control reads the control state in force.
func (m *Store) Control() (store.ControlState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.controlNow(), nil
}

func (m *Store) controlNow() store.ControlState {
	if m.controls.state.Action == "" {
		return store.ControlState{Action: store.ControlNone}
	}
	return m.controls.state
}

// SetControl writes the next state and its record under the store's lock, only from the revision before it.
func (m *Store) SetControl(next store.ControlState, record store.ControlRecord) (store.ControlState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held := m.controlNow()
	if store.Stale(held, next) {
		return held, fmt.Errorf("revision %d: %w", held.Revision, store.ErrStaleControl)
	}
	m.controls.state = next
	m.appendControl(record)
	return next, nil
}

// RecordControl appends a record.
func (m *Store) RecordControl(record store.ControlRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appendControl(record)
	return nil
}

func (m *Store) appendControl(record store.ControlRecord) {
	kept := record
	kept.Seq = int64(len(m.controls.records) + 1)
	kept.Named = slices.Clone(record.Named)
	m.controls.records = append(m.controls.records, kept)
}

// ControlRecords lists the newest records, newest first.
func (m *Store) ControlRecords(limit int) ([]store.ControlRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	newest := slices.Clone(m.controls.records)
	slices.Reverse(newest)
	return newest[:min(limit, len(newest))], nil
}
