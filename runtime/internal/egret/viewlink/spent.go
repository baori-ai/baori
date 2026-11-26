package viewlink

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// spentMode is the mode of the spent-links file: only the connector reads it.
const spentMode = 0o600

// SpentLinks remembers every link nonce used, until the link could no longer pass the time rules, in one file on the
// connector's state volume, so a link works once even across a restart. It keeps a sha256 of each nonce, never the
// nonce itself.
type SpentLinks struct {
	path string
	now  seams.Now
	mu   sync.Mutex
	held map[string]time.Time
}

// spentFile is the file's shape: the hash of each spent nonce and when it may be forgotten.
type spentFile struct {
	Spent map[string]time.Time `json:"spent"`
}

// OpenSpent reads the spent links kept at path, none when the file does not exist yet. A file that does not read
// refuses to open, so a damaged file never lets a used link work again.
func OpenSpent(path string, now seams.Now) (*SpentLinks, error) {
	s := &SpentLinks{path: path, now: now, held: map[string]time.Time{}}
	raw, err := os.ReadFile(path) //nolint:gosec // the connector's own state file, named by its operator
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the spent viewing links: %w", err)
	}
	var file spentFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("reading the spent viewing links: %w", err)
	}
	for hash, until := range file.Spent {
		s.held[hash] = until
	}
	return s, nil
}

// Spend marks a nonce used until a time and reports whether it was fresh: false when it was used before. The file is
// written before Spend answers true, so a used link stays used after a restart; a write that fails is an error and
// the link is not answered.
func (s *SpentLinks) Spend(nonce string, until time.Time) (bool, error) {
	sum := sha256.Sum256([]byte(nonce))
	hash := hex.EncodeToString(sum[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if kept, ok := s.held[hash]; ok && !now.After(kept) {
		return false, nil
	}
	next := map[string]time.Time{hash: until}
	for held, kept := range s.held {
		if !now.After(kept) {
			next[held] = kept
		}
	}
	if err := s.write(next); err != nil {
		return false, err
	}
	s.held = next
	return true, nil
}

// write replaces the file atomically: a temp file beside it, mode 0600, then renamed over the old one. A map of hex
// strings to times always encodes.
func (s *SpentLinks) write(held map[string]time.Time) error {
	raw, _ := json.Marshal(spentFile{Spent: held})
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, raw, spentMode); err != nil {
		return fmt.Errorf("writing the spent viewing links: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("writing the spent viewing links: %w", err)
	}
	return nil
}
