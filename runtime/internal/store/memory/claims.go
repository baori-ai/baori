package memory

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"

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

func (c *leaseBook) delivered(runID string, res store.StepResult) {
	if res.Status == events.StatusWaiting {
		return
	}
	took := store.Took{Path: res.Path, Attempt: res.Attempt}
	for i, answer := range c.answers[runID] {
		mark := store.Took{Path: answer.Path, Attempt: answer.Attempt}
		if mark == took || (res.Took != nil && mark == *res.Took) {
			c.answers[runID][i].Delivered = true
		}
	}
}

// LapsedRuns lists a page of the runs of a status whose run lease lapsed or that hold none, by creation order.
func (m *Store) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	found := []string{}
	for at := int(max(after, 0)); at < len(m.runOrder) && len(found) < limit; at++ {
		id := m.runOrder[at]
		held, leased := m.leases.held[repeatID(store.LeaseRun, id)]
		if m.runs[id].run.Status == status && (!leased || !now.Before(held.Until)) {
			found, after = append(found, id), int64(at+1)
		}
	}
	return found, after, nil
}

// UndeliveredAnswers lists a page of the ticket answers not yet delivered to waiting runs, by run, path and attempt.
func (m *Store) UndeliveredAnswers(after store.TicketAnswer, limit int) ([]store.TicketAnswer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	found := []store.TicketAnswer{}
	for runID, answers := range m.leases.answers {
		record, ok := m.runs[runID]
		if !ok || record.run.Status != store.RunWaiting {
			continue
		}
		for _, answer := range answers {
			if !answer.Delivered && answerOrder(after, answer) < 0 {
				found = append(found, answer)
			}
		}
	}
	slices.SortFunc(found, answerOrder)
	return found[:min(len(found), limit)], nil
}

func answerOrder(a, b store.TicketAnswer) int {
	return cmp.Or(cmp.Compare(a.RunID, b.RunID), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Attempt, b.Attempt))
}

// HoldAnswer keeps an early answer at the next attempt under its run and path, unless it repeats one held there, and
// refuses it when most are held there not yet delivered.
func (m *Store) HoldAnswer(answer store.TicketAnswer, most int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	doc, err := json.Marshal(answer.Payload)
	if err != nil {
		return false, err
	}
	last, waiting := 0, 0
	for _, seen := range m.leases.answers[answer.RunID] {
		if seen.Path != answer.Path {
			continue
		}
		if same, _ := json.Marshal(seen.Payload); bytes.Equal(same, doc) {
			return false, nil
		}
		last = max(last, seen.Attempt)
		if !seen.Delivered {
			waiting++
		}
	}
	if waiting >= most {
		return false, store.ErrHeldFull
	}
	answer.Attempt, answer.Payload = last+1, store.CloneValue(answer.Payload)
	m.leases.answers[answer.RunID] = append(m.leases.answers[answer.RunID], answer)
	return true, nil
}

// ForgetHeld deletes at most limit held answers under a path prefix whose run ended or is gone, oldest first.
func (m *Store) ForgetHeld(prefix string, limit int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.leases.ready()
	ended := []store.TicketAnswer{}
	for runID, answers := range m.leases.answers {
		if record, ok := m.runs[runID]; ok && !endedStatus(record.run.Status) {
			continue
		}
		for _, answer := range answers {
			if strings.HasPrefix(answer.Path, prefix) {
				ended = append(ended, answer)
			}
		}
	}
	slices.SortFunc(ended, func(a, b store.TicketAnswer) int { return a.At.Compare(b.At) })
	ended = ended[:min(len(ended), limit)]
	for _, gone := range ended {
		m.leases.answers[gone.RunID] = slices.DeleteFunc(m.leases.answers[gone.RunID], func(a store.TicketAnswer) bool {
			return a.Path == gone.Path && a.Attempt == gone.Attempt
		})
	}
	return len(ended), nil
}

func endedStatus(status string) bool {
	return slices.Contains([]string{store.RunCompleted, store.RunStopped, store.RunFailed, store.RunSkipped}, status)
}
