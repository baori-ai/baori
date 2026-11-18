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
	m.repeats.save(record)
	return nil
}

func (b *repeatBook) save(record store.Repeat) {
	id := repeatID(record.Scope, record.Key)
	if found, held := b.records[id]; held {
		found.Value = record
		b.order.MoveToBack(found)
		return
	}
	for len(b.records) >= b.cap {
		b.dropOldest()
	}
	b.records[id] = b.order.PushBack(record)
}

// ClaimRepeat claims a repeat key with a pending record when no live record holds it, under the store's one lock.
func (m *Store) ClaimRepeat(claim store.Repeat, now time.Time) (store.Repeat, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repeats.sweep(now)
	found, held := m.repeats.records[repeatID(claim.Scope, claim.Key)]
	if held && now.Before(m.repeats.recordOf(found).Expires) {
		return m.repeats.recordOf(found), false, nil
	}
	claim.RunID = ""
	m.repeats.save(claim)
	return claim, true, nil
}

// SettleRepeat keeps the run of a claim only while the key still holds that pending claim, by its lease.
func (m *Store) SettleRepeat(record store.Repeat, lease time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.repeats.holds(record.Scope, record.Key, lease) {
		return false, nil
	}
	m.repeats.save(record)
	return true, nil
}

// ForgetRepeat drops the pending claim of a repeat key while it is the one with the lease given, and leaves a record
// that has its run or a claim another guard took over.
func (m *Store) ForgetRepeat(scope, key string, lease time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.repeats.holds(scope, key, lease) {
		m.repeats.forget(m.repeats.records[repeatID(scope, key)])
	}
	return nil
}

// holds says whether a key's record is still the pending claim with the lease given.
func (b *repeatBook) holds(scope, key string, lease time.Time) bool {
	found, held := b.records[repeatID(scope, key)]
	if !held {
		return false
	}
	record := b.recordOf(found)
	return record.RunID == "" && record.Expires.Equal(lease)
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
