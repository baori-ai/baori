package memory

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// NudgeApproval marks the reminder and the escalation of a pending approval that are due by the given time, each once,
// and lists the ones this call marked, so exactly one caller goes on to tell people.
func (m *Store) NudgeApproval(id string, at time.Time) (store.Approval, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	approval, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, nil, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	marked := []string{}
	if approval.Status != store.ApprovalPending {
		return cloneApproval(*approval), marked, nil
	}
	if due(approval.RemindAt, approval.Reminded, at) {
		approval.Reminded = true
		marked = append(marked, store.NudgeRemind)
	}
	if due(approval.EscalateAt, approval.Escalated, at) {
		approval.Escalated = true
		marked = append(marked, store.NudgeEscalate)
	}
	return cloneApproval(*approval), marked, nil
}

func due(when time.Time, sent bool, at time.Time) bool {
	return !when.IsZero() && !sent && !at.Before(when)
}
