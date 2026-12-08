package testenv

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
)

// Retention is how long a held message is kept before it is deleted.
const Retention = 7 * 24 * time.Hour

const (
	heldLabel  = "baori held message seal key v1"
	connLabel  = "baori held message connection id key v1"
	heldSuffix = ".held"
	dirMode    = 0o700
	fileMode   = 0o600
)

// The reasons a message is held, which are also its codes in the counts.
const (
	ReasonOutsideReach = "outside-reach"
	// CodeFirstContactHeld is the code of a first message held until a person checks the connection, in the counts.
	CodeFirstContactHeld = "first-contact-held"
	ReasonFirstContact   = CodeFirstContactHeld
)

// Errors of the held store.
var (
	ErrNoKey   = errors.New("testenv: held messages need the guard's sealing secret")
	ErrNoHeld  = errors.New("testenv: that held message is not kept, or has been deleted")
	ErrSealed  = errors.New("testenv: a held message does not open under the sealing secret")
	ErrNotHeld = errors.New("testenv: a message can be sent only to a person the environment may reach")
)

// Held is one message the environment kept instead of delivering it.
type Held struct {
	ID         string          `json:"id"`
	At         time.Time       `json:"at"`
	Connection string          `json:"connection"`
	Recipients []string        `json:"recipients"`
	Reason     string          `json:"reason"`
	Message    json.RawMessage `json:"message"`
}

// HeldInfo is what a listing shows of a held message: no recipient and no body.
type HeldInfo struct {
	ID         string
	At         time.Time
	Connection string
	Reason     string
}

// Day is the count of held messages kept for one day.
type Day struct {
	Day   string
	Count int
}

// Store keeps held messages sealed through the sealing job, one file each, in one folder per day.
type Store struct {
	dir  string
	aead heldCipher
	conn []byte
	now  func() time.Time
}

// The key ids a held message names. They are labels, never derived from the key.
const (
	heldKeyID    cryptojob.KeyID = "s1:held"
	heldOldKeyID cryptojob.KeyID = "s1:held-hmac"
	keySize                      = 32
	legacyNonce                  = 12
)

// NewStore opens the store in dir under keys derived from the guard's sealing secret with the kdf job (HKDF-SHA256).
// A message held before, under the old derivation (HMAC-SHA256 of the label), still opens while the crypto suite
// accepts untagged values, and is sealed again under the new key when it is next read. The folder is made when
// missing.
func NewStore(dir string, secret []byte, now func() time.Time) (*Store, error) {
	if len(secret) == 0 {
		return nil, ErrNoKey
	}
	seal, err := derived(secret, heldLabel)
	if err != nil {
		return nil, err
	}
	conn, err := derived(secret, connLabel)
	if err != nil {
		return nil, err
	}
	aead, err := newHeldCipher(secret, seal)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("testenv: the held folder: %w", err)
	}
	return &Store{dir: dir, aead: aead, conn: conn, now: now}, nil
}

// derived splits a key for one use out of the sealing secret with the kdf job.
func derived(secret []byte, label string) ([]byte, error) {
	key, err := cryptojob.DeriveKey(cryptojob.RawSecret(secret), nil, label, keySize)
	if err != nil {
		return nil, fmt.Errorf("testenv: %w", err)
	}
	return key, nil
}

// heldCipher seals held messages under the derived key, and opens those sealed before the tag under the old
// derivation as legacy.
type heldCipher struct {
	ring *sealing.Ring
}

func newHeldCipher(secret, seal []byte) (heldCipher, error) {
	current, err := sealing.NewKey(heldKeyID, seal)
	if err != nil {
		return heldCipher{}, fmt.Errorf("testenv: %w", err)
	}
	material, err := cryptojob.MAC(cryptojob.RawSecret(secret), []byte(heldLabel))
	if err != nil {
		return heldCipher{}, fmt.Errorf("testenv: %w", err)
	}
	old, err := sealing.NewKey(heldOldKeyID, material)
	if err != nil {
		return heldCipher{}, fmt.Errorf("testenv: %w", err)
	}
	return heldCipher{ring: sealing.NewRing(current).WithLegacy(old)}, nil
}

// NonceSize is the shortest a sealed message can be: the nonce of a message sealed before the tag.
func (c heldCipher) NonceSize() int { return legacyNonce }

// Seal appends to dst plaintext sealed under the current key and bound to ad, as cipher.AEAD does. The sealing job
// draws its own nonce, so the one given is not used; nothing is appended when it cannot seal.
func (c heldCipher) Seal(dst, _, plaintext, ad []byte) []byte {
	sealed, err := c.seal(time.Now(), plaintext, ad)
	if err != nil {
		return dst
	}
	return append(dst, sealed...)
}

func (c heldCipher) seal(now time.Time, plaintext, ad []byte) ([]byte, error) {
	return sealing.Seal(c.ring, now, plaintext, ad)
}

func (c heldCipher) open(now time.Time, sealed, ad []byte) ([]byte, cryptojob.Opened, error) {
	return sealing.Open(now, sealed, ad, c.ring)
}

// ConnectionID is the opaque id a connection is counted under: it never carries the connection's own name.
func (s *Store) ConnectionID(name string) string {
	return s.stamp(name, 8)
}

// stamp is the first n bytes of the mac job over text under the connection key, as hex.
func (s *Store) stamp(text string, n int) string {
	sum, err := cryptojob.MAC(cryptojob.RawSecret(s.conn), []byte(text))
	if err != nil || len(sum) < n {
		return ""
	}
	return hex.EncodeToString(sum[:n])
}

// referenceLabel keys the reference a step is told for a held message, apart from the connection ids.
const referenceLabel = "held-reference:"

// Reference is what the step that sent a held message is told it is called: an opaque name derived from the id under
// the sealing secret. It names the message in the step's own records but cannot be turned back into the id, so the
// app or agent that sent the message can never ask for it to be sent on.
func (s *Store) Reference(id string) string {
	return s.stamp(referenceLabel+id, 12)
}

// Put keeps a message encrypted under today's folder and gives its id.
func (s *Store) Put(held Held) (string, error) {
	at := s.now()
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	held.ID = strconv.FormatInt(at.Unix(), 10) + "-" + hex.EncodeToString(random)
	held.At = at.UTC()
	plain, err := json.Marshal(held)
	if err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	sealed, err := s.aead.seal(at, plain, []byte(held.ID))
	if err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	folder := filepath.Join(s.dir, day(at))
	if err := os.MkdirAll(folder, dirMode); err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	if err := os.WriteFile(filepath.Join(folder, held.ID+heldSuffix), sealed, fileMode); err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	return held.ID, nil
}

// locate finds the file of an id, whatever its day.
func (s *Store) locate(id string) (string, error) {
	if strings.ContainsAny(id, `/\.`) || id == "" {
		return "", ErrNoHeld
	}
	days, _ := filepath.Glob(filepath.Join(s.dir, "*", id+heldSuffix))
	if len(days) != 1 {
		return "", ErrNoHeld
	}
	return days[0], nil
}

// Get opens a held message.
func (s *Store) Get(id string) (Held, error) {
	path, err := s.locate(id)
	if err != nil {
		return Held{}, err
	}
	sealed, err := os.ReadFile(path) //nolint:gosec // the path is built from the store's own folder and a checked id
	if err != nil {
		return Held{}, ErrNoHeld
	}
	if len(sealed) < s.aead.NonceSize() {
		return Held{}, ErrSealed
	}
	now := s.now()
	plain, opened, err := s.aead.open(now, sealed, []byte(id))
	if err != nil {
		return Held{}, ErrSealed
	}
	var held Held
	if json.Unmarshal(plain, &held) != nil {
		return Held{}, ErrSealed
	}
	if opened.Stale {
		s.reseal(path, now, plain, id)
	}
	return held, nil
}

// reseal writes a message opened under an old key or the old format again, tagged under the current key. The new
// file replaces the old one in one rename; when that fails the old one stays and is sealed again on the next read.
func (s *Store) reseal(path string, now time.Time, plain []byte, id string) {
	sealed, err := s.aead.seal(now, plain, []byte(id))
	if err != nil {
		return
	}
	next := path + ".next"
	//nolint:gosec // path comes from locate, which keeps to the held folder
	if os.WriteFile(next, sealed, fileMode) != nil || os.Rename(next, path) != nil {
		_ = os.Remove(next)
	}
}

// Delete removes a held message.
func (s *Store) Delete(id string) error {
	path, err := s.locate(id)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Days counts the held messages of each day, oldest first.
func (s *Store) Days() []Day {
	folders, _ := os.ReadDir(s.dir)
	days := []Day{}
	for _, folder := range folders {
		if !folder.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(s.dir, folder.Name(), "*"+heldSuffix))
		if len(files) > 0 {
			days = append(days, Day{Day: folder.Name(), Count: len(files)})
		}
	}
	slices.SortFunc(days, func(a, b Day) int { return strings.Compare(a.Day, b.Day) })
	return days
}

// Purge deletes every held message older than the retention at now and every folder it empties. It gives how many
// messages it deleted.
func (s *Store) Purge() int {
	now := s.now()
	removed := 0
	folders, _ := os.ReadDir(s.dir)
	for _, folder := range folders {
		if !folder.IsDir() {
			continue
		}
		path := filepath.Join(s.dir, folder.Name())
		files, _ := filepath.Glob(filepath.Join(path, "*"+heldSuffix))
		for _, file := range files {
			if expired(filepath.Base(file), now) && os.Remove(file) == nil {
				removed++
			}
		}
		if rest, _ := os.ReadDir(path); len(rest) == 0 {
			_ = os.Remove(path)
		}
	}
	return removed
}

// expired says whether a file named for its held time is seven days old or more at now. A name that does not read is
// never kept.
func expired(name string, now time.Time) bool {
	seconds, _, found := strings.Cut(strings.TrimSuffix(name, heldSuffix), "-")
	held, err := strconv.ParseInt(seconds, 10, 64)
	if !found || err != nil {
		return true
	}
	return !now.Before(time.Unix(held, 0).Add(Retention))
}

// List shows what is held, with no recipient and no body, oldest first.
func (s *Store) List() []HeldInfo {
	infos := []HeldInfo{}
	files, _ := filepath.Glob(filepath.Join(s.dir, "*", "*"+heldSuffix))
	for _, file := range files {
		id := strings.TrimSuffix(filepath.Base(file), heldSuffix)
		if held, err := s.Get(id); err == nil {
			infos = append(infos, HeldInfo{ID: id, At: held.At, Connection: held.Connection, Reason: held.Reason})
		}
	}
	slices.SortFunc(infos, func(a, b HeldInfo) int { return a.At.Compare(b.At) })
	return infos
}
