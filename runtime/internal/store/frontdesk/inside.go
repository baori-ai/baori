package frontdesk

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// DefaultItems is how many items the in-process desk holds at most, so a flood of distinct keys cannot grow it.
const DefaultItems = 100_000

// SweepBatch bounds how many expired items one write removes, on every backend.
const SweepBatch = 100

// Inside is the front desk held in this process, for --store memory and tests: the same rules as the table, under one
// lock, behind the clock seam.
type Inside struct {
	mu    sync.Mutex
	items map[Key]Item
	now   func() time.Time
	cap   int
}

// NewInside gives an empty desk that reads the time from now.
func NewInside(now func() time.Time) *Inside {
	return &Inside{items: map[Key]Item{}, now: now, cap: DefaultItems}
}

// Limit sets how many items the desk holds at most.
func (d *Inside) Limit(size int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cap = max(1, size)
}

// Len counts the items held now, live or not yet swept.
func (d *Inside) Len() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.items)
}

// Put keeps an item, or for an only-if-absent put, keeps it only when no live item holds the key.
func (d *Inside) Put(_ context.Context, put Put) (Outcome, error) {
	if err := CheckPut(put); err != nil {
		return "", err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	held, found := d.items[put.Item.Key]
	if put.OnlyIfAbsent && found && Live(held.ExpiresAt, now) {
		return Exists, nil
	}
	if err := d.room(put.Item.Key, found, now); err != nil {
		return "", err
	}
	item := put.Item
	item.Value = slices.Clone(item.Value)
	item.Count = 0
	d.items[item.Key] = item
	return Written, nil
}

// Get reads a live item; an expired one is nothing.
func (d *Inside) Get(_ context.Context, key Key) (Item, bool, error) {
	if err := Check(key); err != nil {
		return Item{}, false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	held, found := d.items[key]
	if !found || !Live(held.ExpiresAt, d.now()) {
		return Item{}, false, nil
	}
	held.Value = slices.Clone(held.Value)
	return held, true, nil
}

// Delete removes an item, whether or not it is there.
func (d *Inside) Delete(_ context.Context, key Key) error {
	if err := Check(key); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.items, key)
	return nil
}

// Swap replaces or deletes the live item under the key only while it holds exactly was, under the one lock.
func (d *Inside) Swap(_ context.Context, key Key, was Match, next *Item) (bool, error) {
	if err := CheckSwap(key, next); err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	held, found := d.items[key]
	if !found || !Live(held.ExpiresAt, d.now()) || !held.ExpiresAt.Equal(was.ExpiresAt) ||
		!bytes.Equal(held.Value, was.Value) {
		return false, nil
	}
	if next == nil {
		delete(d.items, key)
		return true, nil
	}
	d.items[key] = Item{Key: key, Value: slices.Clone(next.Value), ExpiresAt: next.ExpiresAt}
	return true, nil
}

// Increment adds by to the count of a live item and keeps its expiry, or starts a missing or expired one at by with
// the expiry given, and answers the count.
func (d *Inside) Increment(_ context.Context, key Key, by int64, expiresAt time.Time) (int64, error) {
	if err := CheckIncrement(key, expiresAt); err != nil {
		return 0, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	held, found := d.items[key]
	if found && Live(held.ExpiresAt, now) {
		held.Count += by
		d.items[key] = held
		return held.Count, nil
	}
	if err := d.room(key, found, now); err != nil {
		return 0, err
	}
	d.items[key] = Item{Key: key, Count: by, ExpiresAt: expiresAt}
	return by, nil
}

// room sweeps a bounded batch of expired items, then refuses a new key when the desk is still at its cap, so a full
// desk fails closed rather than dropping a live item.
func (d *Inside) room(key Key, found bool, now time.Time) error {
	looked := 0
	for other, item := range d.items {
		if looked == SweepBatch {
			break
		}
		looked++
		if !Live(item.ExpiresAt, now) && other != key {
			delete(d.items, other)
		}
	}
	if !found && len(d.items) >= d.cap {
		return fmt.Errorf("%w: it holds %d items, its cap", ErrUnreachable, d.cap)
	}
	return nil
}
