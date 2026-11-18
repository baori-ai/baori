package memory

import (
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// claims holds the leases by scope and key and the ticket answers by run, path and attempt.
type leaseBook struct {
	held    map[string]store.Lease
	answers map[string][]store.TicketAnswer
}

func (c *leaseBook) ready() {
	if c.held == nil {
		c.held = map[string]store.Lease{}
		c.answers = map[string][]store.TicketAnswer{}
	}
}

// TakeLease takes a lease that is free, lapsed or this holder's own, under the store's lock.
func (m *Store) TakeLease(lease store.Lease, now time.Time) (store.Lease, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	id := repeatID(lease.Scope, lease.Key)
	held, found := m.leases.held[id]
	if !store.LeaseFree(held, found, lease.Holder, now) {
		return held, false, nil
	}
	m.leases.held[id] = lease
	return lease, true, nil
}

// FreeLease drops a lease while the holder given holds it.
func (m *Store) FreeLease(scope, key, holder string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	id := repeatID(scope, key)
	if held, found := m.leases.held[id]; !found || held.Holder != holder {
		return false, nil
	}
	delete(m.leases.held, id)
	return true, nil
}

// HeldLease reads a live lease.
func (m *Store) HeldLease(scope, key string, now time.Time) (store.Lease, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	held, found := m.leases.held[repeatID(scope, key)]
	if !found || !now.Before(held.Until) {
		return store.Lease{}, false, nil
	}
	return held, true, nil
}

// SaveTicketAnswer keeps the first answer of a run, path and attempt.
func (m *Store) SaveTicketAnswer(answer store.TicketAnswer) (store.TicketAnswer, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	kept := m.leases.answers[answer.RunID]
	at := slices.IndexFunc(kept, func(seen store.TicketAnswer) bool {
		return seen.Path == answer.Path && seen.Attempt == answer.Attempt
	})
	if at >= 0 {
		return kept[at], false, nil
	}
	m.leases.answers[answer.RunID] = append(kept, answer)
	return answer, true, nil
}

// TicketAnswers lists a run's ticket answers, oldest first.
func (m *Store) TicketAnswers(runID string) ([]store.TicketAnswer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	return slices.Clone(m.leases.answers[runID]), nil
}
