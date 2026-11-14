package memory

import (
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// DefaultBuckets is how many rate limit buckets the store holds at most, so a flood of distinct callers cannot grow it.
const DefaultBuckets = 100_000

// bucketBook keeps each rate limit bucket as the time it is full again. A full bucket is the same as none, so it is
// dropped, and the book never holds more than its cap.
type bucketBook struct {
	full map[string]time.Time
	cap  int
}

func newBucketBook(size int) bucketBook {
	return bucketBook{full: map[string]time.Time{}, cap: max(1, size)}
}

// LimitBuckets sets how many buckets the store holds at most.
func (m *Store) LimitBuckets(size int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buckets.cap = max(1, size)
}

// Buckets counts the buckets held now.
func (m *Store) Buckets() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.buckets.full)
}

// TakeToken reads a bucket and spends one token of it when the take spends, under the store's one lock.
func (m *Store) TakeToken(take store.Take) (store.Taken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.buckets.sweep(take.Now)
	fullAt, held := m.buckets.full[take.ID]
	next, taken := store.Spent(fullAt, held, take)
	if taken.OK && take.Spend {
		m.buckets.hold(take.ID, next)
	}
	return taken, nil
}

// hold keeps a bucket, making room first by dropping one held bucket when the book is at its cap.
func (b *bucketBook) hold(id string, fullAt time.Time) {
	if _, held := b.full[id]; !held && len(b.full) >= b.cap {
		for other := range b.full {
			delete(b.full, other)
			break
		}
	}
	b.full[id] = fullAt
}

// sweep drops up to sweepBatch buckets that are full again by now.
func (b *bucketBook) sweep(now time.Time) {
	looked := 0
	for id, fullAt := range b.full {
		if looked == sweepBatch {
			return
		}
		looked++
		if !fullAt.After(now) {
			delete(b.full, id)
		}
	}
}
