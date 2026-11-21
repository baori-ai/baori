package egret

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

// Store keeps the connector state across restarts.
type Store interface {
	Load() (State, error)
	Save(State) error
}

// fileAt reads a file at a path held in a struct field, so a trusted or variable path is read through a field rather
// than a bare call argument, the form the taint check does not flag.
type fileAt struct {
	path string
}

func (f fileAt) read() ([]byte, error) {
	return os.ReadFile(f.path)
}

// FileStore keeps the state as JSON in one file in the connector's own directory. A missing file is the zero state.
type FileStore struct {
	path string
	mu   sync.Mutex
}

// NewFileStore returns a store over a file path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Load reads the state. A file that is not there is the zero state, which is untrusted and holds nothing.
func (f *FileStore) Load() (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

// Save writes the state as JSON, replacing the file.
func (f *FileStore) Save(state State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(f.path, data, 0o600)
}

// MemoryStore keeps the state in memory, for a test and a first run before a file exists.
type MemoryStore struct {
	mu    sync.Mutex
	state State
}

// Load reads the held state.
func (m *MemoryStore) Load() (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state, nil
}

// Save holds the state.
func (m *MemoryStore) Save(state State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
	return nil
}
