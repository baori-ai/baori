package widening

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// The file of the waiting widening under the connector's state folder.
const (
	stateFolder = "widening"
	waitingFile = "waiting.json"
)

// Store holds the one widening waiting for a confirmation in widening/waiting.json, written whole to a temporary file
// and renamed, so a restart keeps it and the old policy stays in force meanwhile.
type Store struct {
	path string
	mu   sync.Mutex
}

var _ seams.PendingWidenings = (*Store)(nil)

// Open opens the widening store under the connector's state folder, making its folder.
func Open(dir string) (*Store, error) {
	folder := filepath.Join(dir, stateFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, fmt.Errorf("making %s writable by the connector, then starting it again: %w", folder, err)
	}
	return &Store{path: filepath.Join(folder, waitingFile)}, nil
}

// Hold holds a widening, replacing any waiting one, which can then no longer be confirmed.
func (s *Store) Hold(_ context.Context, w seams.Widening) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(recordOf(w))
	if err != nil {
		return fmt.Errorf("encoding the waiting widening: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".waiting-*")
	if err != nil {
		return fmt.Errorf("writing the waiting widening: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, written := temp.Write(raw)
	if err := errors.Join(written, temp.Sync(), temp.Close()); err != nil {
		return fmt.Errorf("writing the waiting widening: %w", err)
	}
	if err := os.Rename(temp.Name(), s.path); err != nil {
		return fmt.Errorf("writing the waiting widening: %w", err)
	}
	return nil
}

// Waiting gives the waiting widening, false when none waits.
func (s *Store) Waiting(_ context.Context) (seams.Widening, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Store) read() (seams.Widening, bool, error) {
	raw, err := os.ReadFile(s.path) //nolint:gosec // a fixed file under the connector state folder
	if errors.Is(err, fs.ErrNotExist) {
		return seams.Widening{}, false, nil
	}
	var w record
	if err != nil || json.Unmarshal(raw, &w) != nil {
		return seams.Widening{}, false, fmt.Errorf("reading %s; remove it and send the trust policy again: %w",
			s.path, chain.Refuse(chain.CodeStateNotWritable))
	}
	return w.seam(), true, nil
}

// record is a seams.Widening as the waiting file keeps it.
type record struct {
	Digest            string    `json:"digest"`
	PreviousDigest    string    `json:"previous_digest"`
	SignedDigest      string    `json:"signed_digest"`
	Payload           []byte    `json:"payload"`
	Bundle            []byte    `json:"bundle"`
	Signers           []string  `json:"signers"`
	PeopleAdded       int       `json:"people_added"`
	DomainsAdded      []string  `json:"domains_added"`
	EnvironmentsAdded []string  `json:"environments_added"`
	LimitsRaised      bool      `json:"limits_raised"`
	StoredAt          time.Time `json:"stored_at"`
}

func recordOf(w seams.Widening) record {
	return record{
		Digest: w.Digest, PreviousDigest: w.PreviousDigest, SignedDigest: w.Signed.Digest,
		Payload: w.Signed.Payload, Bundle: w.Signed.Bundle,
		Signers: w.Signed.Signers, PeopleAdded: w.PeopleAdded, DomainsAdded: w.DomainsAdded,
		EnvironmentsAdded: w.EnvironmentsAdded, LimitsRaised: w.LimitsRaised, StoredAt: w.StoredAt,
	}
}

func (r record) seam() seams.Widening {
	return seams.Widening{
		Digest: r.Digest, PreviousDigest: r.PreviousDigest,
		Signed:      chain.Signed{Digest: r.SignedDigest, Payload: r.Payload, Bundle: r.Bundle, Signers: r.Signers},
		PeopleAdded: r.PeopleAdded, DomainsAdded: r.DomainsAdded, EnvironmentsAdded: r.EnvironmentsAdded,
		LimitsRaised: r.LimitsRaised, StoredAt: r.StoredAt,
	}
}

// Confirm takes the waiting widening when its digest is the one named and gives its signed policy; any other digest
// is seams.ErrNotFound. Once taken it waits no more.
func (s *Store) Confirm(_ context.Context, digest, _ string) (chain.Signed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok, err := s.read()
	if err != nil {
		return chain.Signed{}, err
	}
	if !ok || w.Digest != digest {
		return chain.Signed{}, seams.ErrNotFound
	}
	if err := os.Remove(s.path); err != nil { //nolint:gosec // a fixed file under the connector state folder
		return chain.Signed{}, fmt.Errorf("taking the waiting widening: %w", err)
	}
	return w.Signed, nil
}
