package runlog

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

// Nonces holds the nonce of every run-log read until its request can no longer be used, so each nonce reads once.
// With a Path the nonces are kept in a file as well, so a restart within five minutes still refuses a replay.
type Nonces struct {
	Path string
	Now  func() time.Time

	mu     sync.Mutex
	held   map[string]time.Time
	loaded bool
}

// Take reports whether the nonce is new and keeps it until it is past usable; false is a replay. An error says the
// nonce could not be kept, and the read is refused.
func (n *Nonces) Take(nonce string, usableUntil time.Time) (bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.load(); err != nil {
		return false, err
	}
	now := n.Now()
	for held, until := range n.held {
		if now.After(until) {
			delete(n.held, held)
		}
	}
	if _, used := n.held[nonce]; used {
		return false, nil
	}
	n.held[nonce] = usableUntil
	return true, n.save()
}

func (n *Nonces) load() error {
	if n.loaded {
		return nil
	}
	n.held = map[string]time.Time{}
	if n.Path != "" {
		raw, err := os.ReadFile(n.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("runlog: reading the used nonces: %w", err)
		case json.Unmarshal(raw, &n.held) != nil:
			return errors.New("runlog: the used nonces file does not read")
		}
	}
	n.loaded = true
	return nil
}

func (n *Nonces) save() error {
	if n.Path == "" {
		return nil
	}
	raw, err := json.Marshal(n.held)
	if err != nil {
		return fmt.Errorf("runlog: keeping the used nonces: %w", err)
	}
	folder := filepath.Dir(n.Path)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return fmt.Errorf("runlog: keeping the used nonces: %w", err)
	}
	return writeFile(folder, n.Path, raw)
}
