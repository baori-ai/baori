// Package golive is the Go live page (AF-D102, FR-35): a production release with its Touch ID approval waits until a
// person confirms its exact digest with the server passkey on GET /_baori/v1/go-live/{release_digest}. Store keeps
// the waiting releases and their confirmations on the state volume (seams.GoLiveConfirmations), and NewHandler serves
// the page, its "See changes" view and the confirmation.
package golive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The file of the Go live state under the connector's state folder, and how many confirmations it keeps.
const (
	stateFolder   = "golive"
	stateFile     = "state.json"
	keepConfirmed = 200
)

// state is what the store keeps: the release waiting in each environment and the confirmations made.
type state struct {
	Waiting   map[string]string       `json:"waiting"`
	Confirmed map[string]confirmation `json:"confirmed"`
}

// confirmation is one seams.Confirmation as the state file keeps it.
type confirmation struct {
	ReleaseDigest string    `json:"release_digest"`
	Environment   string    `json:"environment"`
	Person        string    `json:"person"`
	At            time.Time `json:"at"`
}

func recordOf(c seams.Confirmation) confirmation {
	return confirmation{ReleaseDigest: c.ReleaseDigest, Environment: c.Environment, Person: c.Person, At: c.At}
}

func (c confirmation) seam() seams.Confirmation {
	return seams.Confirmation{ReleaseDigest: c.ReleaseDigest, Environment: c.Environment, Person: c.Person, At: c.At}
}

// Store keeps the releases waiting to go live and their confirmations in golive/state.json, written whole to a
// temporary file and renamed, so a restart forgets neither.
type Store struct {
	path string
	mu   sync.Mutex
}

var _ seams.GoLiveConfirmations = (*Store)(nil)

// Open opens the Go live state under the connector's state folder, making its folder.
func Open(dir string) (*Store, error) {
	folder := filepath.Join(dir, stateFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, fmt.Errorf("making %s writable by the connector, then starting it again: %w", folder, err)
	}
	return &Store{path: filepath.Join(folder, stateFile)}, nil
}

func (s *Store) load() (state, error) {
	out := state{Waiting: map[string]string{}, Confirmed: map[string]confirmation{}}
	raw, err := os.ReadFile(s.path) //nolint:gosec // a fixed file under the connector state folder
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil || json.Unmarshal(raw, &out) != nil {
		return state{}, fmt.Errorf("reading %s; restore it from a backup or remove it: %w", s.path, errors.Join(err,
			errors.New("unreadable Go live state")))
	}
	if out.Waiting == nil {
		out.Waiting = map[string]string{}
	}
	if out.Confirmed == nil {
		out.Confirmed = map[string]confirmation{}
	}
	return out, nil
}

func (s *Store) save(next state) error {
	if len(next.Confirmed) > keepConfirmed {
		all := make([]confirmation, 0, len(next.Confirmed))
		for _, one := range next.Confirmed {
			all = append(all, one)
		}
		slices.SortFunc(all, func(a, b confirmation) int { return a.At.Compare(b.At) })
		for _, old := range all[:len(all)-keepConfirmed] {
			delete(next.Confirmed, old.ReleaseDigest)
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encoding the Go live state: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*")
	if err != nil {
		return fmt.Errorf("writing the Go live state: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }() //nolint:gosec // a temporary file this store made
	_, written := temp.Write(raw)
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing the Go live state: %w", err)
	}
	if err := os.Rename(temp.Name(), s.path); err != nil { //nolint:gosec // fixed files of this store
		return fmt.Errorf("writing the Go live state: %w", err)
	}
	return nil
}

// Wait records a production release waiting to go live. One release waits per environment: a newer one replaces it,
// so a page opened for the earlier release can no longer confirm.
func (s *Store) Wait(_ context.Context, environment, releaseDigest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	if st.Waiting[releaseDigest] == environment {
		return nil
	}
	for digest, waiting := range st.Waiting {
		if waiting == environment {
			delete(st.Waiting, digest)
		}
	}
	st.Waiting[releaseDigest] = environment
	return s.save(st)
}

// Waiting reports whether a release waits to go live and in which environment.
func (s *Store) Waiting(_ context.Context, releaseDigest string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return "", false, err
	}
	environment, ok := st.Waiting[releaseDigest]
	return environment, ok, nil
}

// Confirm confirms a waiting release. A second confirm of the same digest is nil and changes nothing; a release that
// does not wait is seams.ErrNotFound.
func (s *Store) Confirm(_ context.Context, c seams.Confirmation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return err
	}
	if _, done := st.Confirmed[c.ReleaseDigest]; done {
		return nil
	}
	if _, ok := st.Waiting[c.ReleaseDigest]; !ok {
		return seams.ErrNotFound
	}
	st.Confirmed[c.ReleaseDigest] = recordOf(c)
	return s.save(st)
}

// Confirmed gives the confirmation of a release, false when it has none.
func (s *Store) Confirmed(_ context.Context, releaseDigest string) (seams.Confirmation, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load()
	if err != nil {
		return seams.Confirmation{}, false, err
	}
	c, ok := st.Confirmed[releaseDigest]
	return c.seam(), ok, nil
}
