package checkpoints

import (
	"context"
	"slices"
	"sync"
)

// Inside is the book of --store memory and of tests: everything in this process behind one lock.
type Inside struct {
	mu    sync.Mutex
	loops map[[2]string]*held
}

type held struct {
	cp    Checkpoint
	items []Item
	place map[string]int
}

// NewInside gives an empty book in this process.
func NewInside() *Inside {
	return &Inside{loops: map[[2]string]*held{}}
}

var _ Book = (*Inside)(nil)

// Save writes the checkpoint and its batch under the lock, a repeated key replaced in its place.
func (b *Inside) Save(_ context.Context, cp Checkpoint, items []Item) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.loops[[2]string{cp.Run, cp.Loop}]
	if h == nil {
		h = &held{place: map[string]int{}}
		b.loops[[2]string{cp.Run, cp.Loop}] = h
	}
	h.cp = clone(cp)
	for _, item := range items {
		item.Doc = slices.Clone(item.Doc)
		if at, ok := h.place[item.Key]; ok {
			h.items[at] = item
			continue
		}
		h.place[item.Key] = len(h.items)
		h.items = append(h.items, item)
	}
	return nil
}

// Checkpoint reads a loop's last checkpoint.
func (b *Inside) Checkpoint(_ context.Context, run, loop string) (Checkpoint, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.loops[[2]string{run, loop}]
	if h == nil {
		return Checkpoint{}, false, nil
	}
	return clone(h.cp), true, nil
}

// Items reads a loop's item results in the order they were first saved.
func (b *Inside) Items(_ context.Context, run, loop string) ([]Item, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h := b.loops[[2]string{run, loop}]
	if h == nil {
		return []Item{}, nil
	}
	found := make([]Item, len(h.items))
	for i, item := range h.items {
		found[i] = Item{Key: item.Key, Doc: slices.Clone(item.Doc)}
	}
	return found, nil
}

// Forget removes every loop of a run.
func (b *Inside) Forget(_ context.Context, run string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for key := range b.loops {
		if key[0] == run {
			delete(b.loops, key)
		}
	}
	return nil
}

func clone(cp Checkpoint) Checkpoint {
	cp.Carried = slices.Clone(cp.Carried)
	return cp
}
