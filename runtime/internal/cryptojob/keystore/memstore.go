package keystore

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// Memory is a backend held in this process only: a test's backend and a dev session's, whose keys end with it. Like
// every backend it creates a record once and only appends markers after it.
func Memory() Backend { return &memory{held: map[cryptojob.KeyID]*memoryKey{}} }

type memoryKey struct {
	record  []byte
	markers [][]byte
}

type memory struct {
	mu   sync.Mutex
	held map[cryptojob.KeyID]*memoryKey
}

func (m *memory) Create(_ context.Context, id cryptojob.KeyID, record []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, found := m.held[id]; found {
		return fmt.Errorf("key %s: %w", id, fs.ErrExist)
	}
	m.held[id] = &memoryKey{record: slices.Clone(record)}
	return nil
}

func (m *memory) Append(_ context.Context, id cryptojob.KeyID, marker []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, found := m.held[id]
	if !found {
		return fmt.Errorf("key %s: %w", id, fs.ErrNotExist)
	}
	k.markers = append(k.markers, slices.Clone(marker))
	return nil
}

func (m *memory) Read(_ context.Context, id cryptojob.KeyID) ([]byte, [][]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k, found := m.held[id]
	if !found {
		return nil, nil, fmt.Errorf("key %s: %w", id, fs.ErrNotExist)
	}
	markers := make([][]byte, 0, len(k.markers))
	for _, held := range k.markers {
		markers = append(markers, slices.Clone(held))
	}
	return slices.Clone(k.record), markers, nil
}

func (m *memory) IDs(context.Context) ([]cryptojob.KeyID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Sorted(maps.Keys(m.held)), nil
}
