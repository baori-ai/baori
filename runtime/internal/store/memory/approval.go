package memory

import (
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/approval"
)

// CreateApproval records a new approval.
func (m *Store) CreateApproval(given store.Approval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.approvals[given.ID]; ok {
		return fmt.Errorf("approval %s: %w", given.ID, store.ErrExists)
	}
	saved := approval.Opened(given)
	m.approvals[given.ID] = &saved
	m.apOrder = append(m.apOrder, given.ID)
	return nil
}

// AnswerApproval takes one answer under the store's lock, by the rules every driver shares.
func (m *Store) AnswerApproval(id string, a store.Answer) (store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	changed := store.CloneApproval(*held)
	if err := approval.Take(&changed, a); err != nil {
		return store.Approval{}, err
	}
	*held = changed
	return store.CloneApproval(changed), nil
}

// Approval reads one approval whatever its status.
func (m *Store) Approval(id string) (store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	return store.CloneApproval(*held), nil
}

// PendingApprovals lists the approvals still waiting for answers, oldest first.
func (m *Store) PendingApprovals() ([]store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	pending := []store.Approval{}
	for _, id := range m.apOrder {
		if m.approvals[id].Status == store.ApprovalPending {
			pending = append(pending, store.CloneApproval(*m.approvals[id]))
		}
	}
	return pending, nil
}

// AnsweredApprovals lists a page of the approvals no longer pending of waiting runs that hold no live lease.
func (m *Store) AnsweredApprovals(now time.Time, after int64, limit int) ([]store.Approval, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	found := []store.Approval{}
	for at := int(max(after, 0)); at < len(m.apOrder) && len(found) < limit; at++ {
		one := m.approvals[m.apOrder[at]]
		record, kept := m.runs[one.RunID]
		held, leased := m.leases.held[repeatID(store.LeaseRun, one.RunID)]
		if one.Status == store.ApprovalPending || !kept || record.run.Status != store.RunWaiting ||
			(leased && now.Before(held.Until)) {
			continue
		}
		found, after = append(found, store.CloneApproval(*one)), int64(at+1)
	}
	return found, after, nil
}

// ExpireApproval moves a pending approval to expired when its deadline has come by the given time, and tells whether
// this call did it, so exactly one caller goes on to stop the run. An approval with no deadline never expires.
func (m *Store) ExpireApproval(id string, at time.Time) (store.Approval, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, false, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	done := approval.Expire(held, at)
	return store.CloneApproval(*held), done, nil
}

// ShiftApproval moves the times of a pending approval on by a duration.
func (m *Store) ShiftApproval(id string, by time.Duration) (store.Approval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	approval.Shift(held, by)
	return store.CloneApproval(*held), nil
}

// CloseApproval moves a pending approval to expired whatever its deadline.
func (m *Store) CloseApproval(id string) (store.Approval, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, false, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	done := approval.Close(held)
	return store.CloneApproval(*held), done, nil
}

// NudgeApproval marks the reminder and the escalation of a pending approval that are due by the given time, each once,
// and lists the ones this call marked, so exactly one caller goes on to tell people.
func (m *Store) NudgeApproval(id string, at time.Time) (store.Approval, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	held, ok := m.approvals[id]
	if !ok {
		return store.Approval{}, nil, fmt.Errorf("approval %s: %w", id, store.ErrNotFound)
	}
	marked := approval.Nudge(held, at)
	return store.CloneApproval(*held), marked, nil
}
