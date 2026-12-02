package setup

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// heldFile is the file under the connector folder the pasted key is held in until enrolment succeeds. A connector
// older than the set-up page never reads it.
const heldFile = "setup-proof-key"

// keyLength is the length of the enrolment proof key: 64 lowercase hex characters.
const keyLength = 64

// errHeld is what a second hold gets: a key is already held and is never replaced.
var errHeld = errors.New("a set-up key is already held")

// Held is the write-once store of the enrolment proof key the set-up page takes: at most one key, only one whose
// sha256 is the digest the install carries, written 0600 through a create-exclusive temp file renamed into place, and
// read again on the next start until enrolment succeeds.
type Held struct {
	path   string
	digest [sha256.Size]byte
	mu     sync.Mutex
	key    []byte
	ready  chan struct{}
}

// openHeld opens the held store in dir, reading a key an earlier start held. A held file that is not a key of this
// digest stops the start: the store never holds a key the digest does not name.
func openHeld(dir string, digest [sha256.Size]byte) (*Held, error) {
	h := &Held{path: filepath.Join(dir, heldFile), digest: digest, ready: make(chan struct{})}
	raw, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the held set-up key in %s could not be read: %w", h.path, err)
	}
	if !wellFormed(string(raw)) || !h.matches(raw) {
		return nil, fmt.Errorf("the held set-up key in %s is not the key %s names; remove the file and paste the "+
			"key on the set-up page again", h.path, DigestSetting)
	}
	h.key = raw
	close(h.ready)
	return h, nil
}

// matches compares the key's sha256 with the digest in constant time.
func (h *Held) matches(key []byte) bool {
	sum := sha256.Sum256(key)
	return subtle.ConstantTimeCompare(sum[:], h.digest[:]) == 1
}

// hold writes the key once and runs held before any waiter sees it. A second hold, whatever its key, gets errHeld and
// leaves the held file as it is.
func (h *Held) hold(key []byte, held func()) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.key != nil {
		return errHeld
	}
	switch _, err := os.Lstat(h.path); {
	case err == nil:
		return errHeld
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("the set-up key could not be held in %s: %w", h.path, err)
	}
	if err := writeOnce(h.path, key); err != nil {
		return err
	}
	h.key = append([]byte(nil), key...)
	held()
	close(h.ready)
	return nil
}

// writeOnce writes the key to a temp file made create-exclusive with mode 0600 beside path, syncs it, renames it into
// place and syncs the folder, so a reader sees no key or the whole key and a crash after the hold keeps it. A folder
// that cannot be synced leaves no key behind.
func writeOnce(path string, key []byte) (err error) {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+heldFile+"-*")
	if err != nil {
		return fmt.Errorf("the set-up key could not be held in %s: %w", filepath.Dir(path), err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(temp.Name())
		}
	}()
	if err = temp.Chmod(0o600); err == nil {
		if _, err = temp.Write(key); err == nil {
			err = temp.Sync()
		}
	}
	if closed := temp.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return fmt.Errorf("the set-up key could not be held in %s: %w", filepath.Dir(path), err)
	}
	if err = os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("the set-up key could not be held in %s: %w", filepath.Dir(path), err)
	}
	if err = syncDir(filepath.Dir(path)); err != nil {
		_ = os.Remove(path)
	}
	return err
}

// syncDir syncs the folder, so the rename that put the key in place survives a crash.
func syncDir(dir string) error {
	folder, err := os.Open(dir) //nolint:gosec // the connector's own folder
	if err != nil {
		return fmt.Errorf("the set-up key could not be held in %s: %w", dir, err)
	}
	defer func() { _ = folder.Close() }()
	if err := folder.Sync(); err != nil {
		return fmt.Errorf("the set-up key could not be held in %s: %w", dir, err)
	}
	return nil
}

// Wait gives the held key: at once when one is held, else once the set-up page holds one, with no time limit. It ends
// with the context's error when the context ends first.
func (h *Held) Wait(ctx context.Context) ([]byte, error) {
	select {
	case <-h.ready:
		return h.heldKey(), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// heldKey is the held key, nil while none is held.
func (h *Held) heldKey() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.key
}

// remove deletes the held file once enrolment succeeded; a file already gone is fine.
func (h *Held) remove() error {
	if err := os.Remove(h.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the held set-up key in %s could not be removed: %w", h.path, err)
	}
	return nil
}
