package testenv

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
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

// Store keeps held messages encrypted with AES-GCM, one file each, in one folder per day.
type Store struct {
	dir  string
	aead cipher.AEAD
	conn []byte
	now  func() time.Time
}

// NewStore opens the store in dir under keys derived from the guard's sealing secret. The folder is made when missing.
func NewStore(dir string, secret []byte, now func() time.Time) (*Store, error) {
	if len(secret) == 0 {
		return nil, ErrNoKey
	}
	block, err := aes.NewCipher(derived(secret, heldLabel))
	if err != nil {
		return nil, fmt.Errorf("testenv: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("testenv: %w", err)
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, fmt.Errorf("testenv: the held folder: %w", err)
	}
	return &Store{dir: dir, aead: aead, conn: derived(secret, connLabel), now: now}, nil
}

func derived(secret []byte, label string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

// ConnectionID is the opaque id a connection is counted under: it never carries the connection's own name.
func (s *Store) ConnectionID(name string) string {
	mac := hmac.New(sha256.New, s.conn)
	mac.Write([]byte(name))
	return hex.EncodeToString(mac.Sum(nil)[:8])
}

// referenceLabel keys the reference a step is told for a held message, apart from the connection ids.
const referenceLabel = "held-reference:"

// Reference is what the step that sent a held message is told it is called: an opaque name derived from the id under
// the sealing secret. It names the message in the step's own records but cannot be turned back into the id, so the
// app or agent that sent the message can never ask for it to be sent on.
func (s *Store) Reference(id string) string {
	mac := hmac.New(sha256.New, s.conn)
	mac.Write([]byte(referenceLabel + id))
	return hex.EncodeToString(mac.Sum(nil)[:12])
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
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("testenv: %w", err)
	}
	sealed := s.aead.Seal(nonce, nonce, plain, []byte(held.ID))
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
	plain, err := s.aead.Open(nil, sealed[:s.aead.NonceSize()], sealed[s.aead.NonceSize():], []byte(id))
	if err != nil {
		return Held{}, ErrSealed
	}
	var held Held
	if json.Unmarshal(plain, &held) != nil {
		return Held{}, ErrSealed
	}
	return held, nil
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
