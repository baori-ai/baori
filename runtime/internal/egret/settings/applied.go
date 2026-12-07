package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// AppliedFile is the file under the connector folder the applied config versions live in, beside road-sequences.json.
const AppliedFile = "config-applied.json"

// Applied is the config version applied for one agent in one environment: its sequence, the digest of its signed
// payload bytes (the chain head the next version's previous must name) and those exact bytes.
type Applied struct {
	Agent       string `json:"agent"`
	Environment string `json:"environment"`
	Sequence    int64  `json:"sequence"`
	Digest      string `json:"digest"`
	Payload     []byte `json:"payload"`
}

// Version reads the applied config version from its signed payload bytes.
func (a Applied) Version() (contract.ConfigVersion, error) {
	var version contract.ConfigVersion
	err := json.Unmarshal(a.Payload, &version)
	return version, err
}

// Store keeps the applied config version per agent and environment. With a Dir it lives in a 0600 file there, written
// by a temporary file and a rename so a reader never sees half of it, and read again on every call so another process
// (the guard's overlay) sees each applied version whole; with none it lives in memory. It is safe for concurrent use.
type Store struct {
	Dir  string
	mu   sync.Mutex
	held map[string]Applied
}

func appliedKey(agent, environment string) string { return agent + "/" + environment }

// Get gives the version applied for an agent in an environment, or false when none was applied.
func (s *Store) Get(agent, environment string) (Applied, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, err := s.load()
	if err != nil {
		return Applied{}, false, err
	}
	one, ok := held[appliedKey(agent, environment)]
	one.Payload = slices.Clone(one.Payload)
	return one, ok, nil
}

// Put records the version applied for its agent and environment, replacing the one before.
func (s *Store) Put(applied Applied) error {
	return s.change(appliedKey(applied.Agent, applied.Environment), &applied)
}

// Remove forgets the version applied for an agent in an environment, as when an apply is undone.
func (s *Store) Remove(agent, environment string) error {
	return s.change(appliedKey(agent, environment), nil)
}

func (s *Store) change(key string, applied *Applied) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, err := s.load()
	if err != nil {
		return err
	}
	next := make(map[string]Applied, len(held)+1)
	for k, v := range held {
		next[k] = v
	}
	if applied == nil {
		delete(next, key)
	} else {
		one := *applied
		one.Payload = slices.Clone(one.Payload)
		next[key] = one
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.held = next
	return nil
}

func (s *Store) load() (map[string]Applied, error) {
	if s.Dir == "" {
		if s.held == nil {
			s.held = map[string]Applied{}
		}
		return s.held, nil
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, AppliedFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Applied{}, nil
	}
	if err != nil {
		return nil, err
	}
	held := map[string]Applied{}
	if err := json.Unmarshal(raw, &held); err != nil {
		return nil, err
	}
	return held, nil
}

func (s *Store) save(held map[string]Applied) error {
	if s.Dir == "" {
		return nil
	}
	raw, err := json.Marshal(held)
	if err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(s.Dir, AppliedFile), ".config-*", raw)
}

// WriteAtomic writes a 0600 file by a temporary file in the same folder, named by the pattern, and a rename, so a
// reader never sees half of it.
func WriteAtomic(path, pattern string, raw []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
