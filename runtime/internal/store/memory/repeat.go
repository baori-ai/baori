package memory

import (
	"container/list"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultRepeats is how many repeat records the store holds at most, so a flood of distinct keys cannot grow it.
const DefaultRepeats = 100_000

// sweepBatch is how many of the oldest records one access looks at to forget the expired ones.
const sweepBatch = 8

// repeatBook keeps repeat records by scope and key, in a list from the oldest saved to the newest, so the oldest goes
// first and a record forgotten or saved again moves or leaves in one step, with no stale entry left behind.
type repeatBook struct {
	records map[string]*list.Element
	order   *list.List
	cap     int
}

func newRepeatBook(size int) repeatBook {
	return repeatBook{records: map[string]*list.Element{}, order: list.New(), cap: max(1, size)}
}

func repeatID(scope, key string) string {
	return scope + "\x00" + key
}

// LimitRepeats sets how many repeat records the store holds at most, forgetting the oldest beyond it.
func (m *Store) LimitRepeats(size int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repeats.cap = max(1, size)
	for len(m.repeats.records) > m.repeats.cap {
		m.repeats.dropOldest()
	}
}

// Repeats counts the repeat records held now.
func (m *Store) Repeats() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.repeats.records)
}

// Repeat reads the record of a repeat key, forgetting it once it has expired.
func (m *Store) Repeat(scope, key string, now time.Time) (store.Repeat, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repeats.sweep(now)
	id := repeatID(scope, key)
	found, ok := m.repeats.records[id]
	if !ok {
		return store.Repeat{}, false, nil
	}
	held := m.repeats.recordOf(found)
	if !now.Before(held.Expires) {
		m.repeats.forget(found)
		return store.Repeat{}, false, nil
	}
	return held, true, nil
}

// SaveRepeat remembers a repeat record as the newest, forgetting the oldest when the store is at its cap.
func (m *Store) SaveRepeat(record store.Repeat) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := repeatID(record.Scope, record.Key)
	if found, held := m.repeats.records[id]; held {
		found.Value = record
		m.repeats.order.MoveToBack(found)
		return nil
	}
	for len(m.repeats.records) >= m.repeats.cap {
		m.repeats.dropOldest()
	}
	m.repeats.records[id] = m.repeats.order.PushBack(record)
	return nil
}

func (b *repeatBook) recordOf(element *list.Element) store.Repeat {
	held, _ := element.Value.(store.Repeat)
	return held
}

// forget removes one record from the map and the order alike.
func (b *repeatBook) forget(element *list.Element) {
	held := b.recordOf(element)
	delete(b.records, repeatID(held.Scope, held.Key))
	b.order.Remove(element)
}

// dropOldest forgets the oldest record held.
func (b *repeatBook) dropOldest() {
	if oldest := b.order.Front(); oldest != nil {
		b.forget(oldest)
	}
}

// sweep looks at up to sweepBatch of the oldest records and forgets those expired, stopping at the first one alive.
func (b *repeatBook) sweep(now time.Time) {
	for range sweepBatch {
		oldest := b.order.Front()
		if oldest == nil || now.Before(b.recordOf(oldest).Expires) {
			return
		}
		b.forget(oldest)
	}
}
