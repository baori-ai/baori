package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Snapshot is everything the driver remembers between commands: the locations and environments it made, what each
// runs, what it keeps for pinned runs, its scaling and its scheduled wakes.
type Snapshot struct {
	Locations    map[string]LocationRecord    `json:"locations"`
	Environments map[string]EnvironmentRecord `json:"environments"`
}

// LocationRecord is one location the driver made.
type LocationRecord struct {
	ID      string            `json:"id"`
	Account string            `json:"account"`
	Region  string            `json:"region"`
	Tags    map[string]string `json:"tags"`
}

// EnvironmentRecord is one attached environment.
type EnvironmentRecord struct {
	ID         string                `json:"id"`
	Location   string                `json:"location"`
	Name       string                `json:"name"`
	Company    string                `json:"company"`
	Tags       map[string]string     `json:"tags"`
	Repository string                `json:"repository"`
	Current    string                `json:"current"`
	Kept       []string              `json:"kept"`
	Awake      bool                  `json:"awake"`
	LastSeen   time.Time             `json:"lastSeen,omitzero"`
	Scaling    ScalingRecord         `json:"scaling"`
	Wakes      map[string]WakeRecord `json:"wakes"`
	Settings   map[string]string     `json:"settings,omitempty"`
}

// ScalingRecord is the scaling an environment was given.
type ScalingRecord struct {
	Lanes      int           `json:"lanes"`
	Reserved   int           `json:"reserved"`
	MemoryMB   int           `json:"memoryMB"`
	SleepAfter time.Duration `json:"sleepAfter"`
}

// WakeRecord is one scheduled wake.
type WakeRecord struct {
	ID     string        `json:"id"`
	Kind   string        `json:"kind"`
	Target string        `json:"target"`
	At     time.Time     `json:"at"`
	Every  time.Duration `json:"every"`
}

// State keeps the snapshot between commands.
type State interface {
	Load() (Snapshot, error)
	Save(Snapshot) error
}

// Memory keeps the snapshot in this process only.
type Memory struct {
	mu   sync.Mutex
	held []byte
}

// Load gives the kept snapshot, or an empty one.
func (m *Memory) Load() (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return decode(m.held)
}

// Save keeps the snapshot.
func (m *Memory) Save(s Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := json.Marshal(s)
	m.held = data
	return err
}

// File keeps the snapshot in one JSON file, written whole through a temporary file so a crash leaves the old one.
type File string

// Load reads the file; a file that is not there is an empty snapshot.
func (f File) Load() (Snapshot, error) {
	data, err := os.ReadFile(string(f))
	if errors.Is(err, fs.ErrNotExist) {
		return decode(nil)
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("reading the deploy state %s: %w", f, err)
	}
	return decode(data)
}

// Save writes the file whole.
func (f File) Save(s Snapshot) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(string(f)), 0o700); err != nil {
		return fmt.Errorf("making the deploy state folder: %w", err)
	}
	temporary := string(f) + ".new"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("writing the deploy state %s: %w", f, err)
	}
	return os.Rename(temporary, string(f))
}

func decode(data []byte) (Snapshot, error) {
	s := Snapshot{}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s); err != nil {
			return Snapshot{}, fmt.Errorf("the deploy state is not readable: %w", err)
		}
	}
	if s.Locations == nil {
		s.Locations = map[string]LocationRecord{}
	}
	if s.Environments == nil {
		s.Environments = map[string]EnvironmentRecord{}
	}
	return s, nil
}
