package road

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// sequencesFile is the file under the connector folder the road's last accepted sequences live in.
const sequencesFile = "road-sequences.json"

// Sequences keeps the last sequence the road accepted per stream and environment, such as desired of staging, so an
// older or equal one is refused after a restart too. With a Dir it lives in a 0600 file there, written by a temporary
// file and a rename; with none it lives in memory.
type Sequences struct {
	Dir  string
	mu   sync.Mutex
	held map[string]int64
}

// Take accepts a sequence for a stream and environment when it is strictly above the last accepted and records it, or
// gives false and records nothing. An error is a store that cannot be read or written.
func (s *Sequences) Take(stream, environment string, sequence int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return false, err
	}
	key := stream + "/" + environment
	if last, ok := s.held[key]; ok && sequence <= last {
		return false, nil
	}
	s.held[key] = sequence
	return true, s.save()
}

func (s *Sequences) load() error {
	if s.held != nil {
		return nil
	}
	s.held = map[string]int64{}
	if s.Dir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(s.Dir, sequencesFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		s.held = nil
		return err
	}
	if err := json.Unmarshal(raw, &s.held); err != nil {
		s.held = nil
		return err
	}
	return nil
}

func (s *Sequences) save() error {
	if s.Dir == "" {
		return nil
	}
	raw, err := json.Marshal(s.held)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.Dir, sequencesFile), raw)
}

// writeAtomic writes a 0600 file by a temporary file in the same folder and a rename, so a reader never sees half.
func writeAtomic(path string, raw []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".road-*")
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
