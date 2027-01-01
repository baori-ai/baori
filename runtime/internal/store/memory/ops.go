package memory

import (
	"fmt"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// CreateOperation records a write's intent. A later attempt of the same intent has the same id and digest and only
// moves the attempt on; anything else under that id is refused, as is a new attempt once an answer is recorded done.
func (m *Store) CreateOperation(op store.Operation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.ops[op.ID]
	if !ok {
		saved := op
		saved.Key = slices.Clone(op.Key)
		m.ops[op.ID] = &saved
		m.opOrder = append(m.opOrder, op.ID)
		return nil
	}
	if existing.Digest != op.Digest || existing.RunID != op.RunID || existing.Path != op.Path {
		return fmt.Errorf("operation %s: %w", op.ID, store.ErrDigestChanged)
	}
	if existing.Status == store.OpDone {
		return &store.SettledOperation{Operation: *existing}
	}
	existing.Attempt = op.Attempt
	existing.Status = op.Status
	return nil
}

// UpdateOperation moves an operation to a new status. Once its status is done or failed, a further update is refused,
// so a person settling it can only do so once.
func (m *Store) UpdateOperation(id string, outcome store.Outcome) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.ops[id]
	if !ok {
		return fmt.Errorf("operation %s: %w", id, store.ErrNotFound)
	}
	return op.Take(outcome)
}

// Operation reads one operation whatever its status, with the answer it kept.
func (m *Store) Operation(id string) (store.Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.ops[id]
	if !ok {
		return store.Operation{}, fmt.Errorf("operation %s: %w", id, store.ErrNotFound)
	}
	copied := *op
	copied.Key = slices.Clone(op.Key)
	return copied, nil
}

// Unresolved lists a run's operations that were sent and have no recorded answer.
func (m *Store) Unresolved(runID string) ([]store.Operation, error) {
	return m.opsWhere(runID, func(op *store.Operation) bool {
		return op.Status == store.OpSent || op.Status == store.OpUnknown
	}), nil
}

// Unanswered lists a run's operations that are done with no kept answer.
func (m *Store) Unanswered(runID string) ([]store.Operation, error) {
	return m.opsWhere(runID, func(op *store.Operation) bool {
		return op.Status == store.OpDone && op.Answer == nil
	}), nil
}

func (m *Store) opsWhere(runID string, holds func(*store.Operation) bool) []store.Operation {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := []store.Operation{}
	for _, id := range m.opOrder {
		if op := m.ops[id]; op.RunID == runID && holds(op) {
			copied := *op
			copied.Key = slices.Clone(op.Key)
			found = append(found, copied)
		}
	}
	return found
}

// ClaimUnique gives a key to one operation, ever: the holder may claim it again, anyone else is told no.
func (m *Store) ClaimUnique(tool string, key []string, opID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	claim := tool + "\x00" + strings.Join(key, "\x00")
	holder, taken := m.claims[claim]
	if taken {
		return holder == opID, nil
	}
	m.claims[claim] = opID
	return true, nil
}
