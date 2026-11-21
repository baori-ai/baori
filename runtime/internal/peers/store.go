package peers

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// FileStore keeps the last verified list in one file, written whole through a temporary file so a crash never leaves
// half a list.
type FileStore struct {
	path string
}

// NewFileStore returns a store over a file. A missing file holds no list.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Load reads the kept list, empty when none was kept.
func (f *FileStore) Load() (string, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

// Save replaces the kept list.
func (f *FileStore) Save(token string) error {
	temporary, err := os.CreateTemp(filepath.Dir(f.path), ".calls-list-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }()
	if _, err := temporary.WriteString(token); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), f.path)
}

// MemoryStore keeps the list in memory, for a runtime with no disk and for tests.
type MemoryStore struct {
	Token string
}

// Load gives the kept list.
func (m *MemoryStore) Load() (string, error) {
	return m.Token, nil
}

// Save keeps the list.
func (m *MemoryStore) Save(token string) error {
	m.Token = token
	return nil
}
