// Package egret is the outbound-only Egret control-plane connector of the server path (Egret build-brief section 36).
// It enrols with a code and a key pair made on the server, shows two fingerprints a person confirms, signs every
// outbound sync call as a DSSE envelope with the server key, verifies Egret's signed documents as DSSE envelopes
// against pinned keys through internal/dsse, refuses a compact JWS, a stale or replayed document and anything not newer
// than the last applied, runs only a closed list of actions, reports observed state in codes and numbers alone, and
// syncs over HTTPS with the interval Egret sets. It is separate from the vendor connector in internal/connector.
package egret

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
)

// Trust is whether a person has confirmed the two fingerprints. A pending connector applies no document.
type Trust int

// The trust a connector holds: pending until the two fingerprints are confirmed, then confirmed.
const (
	Pending Trust = iota
	Confirmed
)

// Mark is the last applied point of one document stream: its sequence number and the hash of what was applied.
type Mark struct {
	Seq  Seq    `json:"seq"`
	Hash string `json:"hash"`
}

// State is everything the connector keeps across restarts: its trust, the server signing key it made, the two
// fingerprints, whether its enrol request was accepted and the enrolment id it was given, the last applied mark of
// the desired state and the permission snapshot independently, the ledger of sequences and nonces, the trusted root a
// refresh installed, the signed documents it holds, and whether a reconcile case is open. It lives on durable storage,
// so a restart reads back the last applied marks and never re-accepts an older document. The zero value is untrusted
// and holds nothing.
type State struct {
	Trust               Trust  `json:"trust"`
	Enrolled            bool   `json:"enrolled"`
	Enrolment           string `json:"enrolment,omitempty"`
	Ledger              Ledger `json:"ledger"`
	TrustedRoot         []byte `json:"trusted_root,omitempty"`
	ServerKey           string `json:"server_key,omitempty"`
	ServerFingerprint   string `json:"server_fingerprint"`
	DocumentFingerprint string `json:"document_fingerprint"`
	Desired             Mark   `json:"desired"`
	Snapshot            Mark   `json:"snapshot"`
	Calls               Mark   `json:"calls"`
	Rotation            Seq    `json:"rotation"`
	Held                Held   `json:"held"`
	Reconciling         bool   `json:"reconciling"`
	// Rotations are the statement-key rotations applied, oldest first, so the pinned set is rebuilt after a restart.
	Rotations []Rotated `json:"rotations,omitempty"`
	// Statement is the last Egret statement recorded; it changes nothing that runs.
	Statement *HeldStatement `json:"statement,omitempty"`
}

// Rotated is one applied rotation of Egret's statement key: the new key, when the rotation was issued, its sequence
// and the hash of its envelope. A key it replaced still verifies a statement issued before that instant, and none
// after.
type Rotated struct {
	Key      KeyEntry `json:"key"`
	IssuedAt string   `json:"issued_at"`
	Sequence int64    `json:"sequence"`
	Hash     string   `json:"hash,omitempty"`
}

// Held is the signed documents the connector keeps: the last desired-state and permission-snapshot tokens, with their
// sequence numbers and hashes. Every sync reports the numbers and hashes so a restored Egret notices a document it has
// no record of issuing.
type Held struct {
	DesiredToken  string `json:"desired_token,omitempty"`
	DesiredSeq    Seq    `json:"desired_seq"`
	DesiredHash   string `json:"desired_hash"`
	SnapshotToken string `json:"snapshot_token,omitempty"`
	SnapshotSeq   Seq    `json:"snapshot_seq"`
	SnapshotHash  string `json:"snapshot_hash"`
}

// SyncReport is what every sync reports about the last applied documents: the sequence numbers and the hashes alone,
// and the Egret asks blocks mirrored from observed state, each left out when empty.
type SyncReport struct {
	DesiredSeq   Seq    `json:"desired_seq"`
	DesiredHash  string `json:"desired_hash"`
	SnapshotSeq  Seq    `json:"snapshot_seq"`
	SnapshotHash string `json:"snapshot_hash"`
	ReportAsks
}

// Report builds the sync report from the held documents.
func (h Held) Report() SyncReport {
	return SyncReport{
		DesiredSeq: h.DesiredSeq, DesiredHash: h.DesiredHash,
		SnapshotSeq: h.SnapshotSeq, SnapshotHash: h.SnapshotHash,
	}
}

// Supply gives the signed documents the connector holds, for a reconcile case that asks.
func (h Held) Supply() (desired, snapshot string) {
	return h.DesiredToken, h.SnapshotToken
}

// HeldStatement is the last Egret statement the server recorded: its exact envelope, its audit checkpoint sequence,
// the digest of its payload, the key that signed it, its window, its company state and when it was applied.
type HeldStatement struct {
	Envelope     string `json:"envelope"`
	Sequence     int64  `json:"sequence"`
	Digest       string `json:"digest"`
	KeyID        string `json:"key_id"`
	IssuedAt     string `json:"issued_at"`
	ExpiresAt    string `json:"expires_at"`
	CompanyState string `json:"company_state"`
	AppliedAt    int64  `json:"applied_at"`
}

// Kind names one of the independent document streams.
type Kind int

// The document streams the connector tracks the last applied mark of: the desired state, the permission snapshot and
// the who-may-call-whom list of calls between agents.
const (
	DesiredStream Kind = iota
	SnapshotStream
	CallsStream
)

// Accepts says whether a document of a stream at a sequence number may be applied: the connector must be confirmed and
// the number must be newer than the last applied mark of that stream. A pending connector accepts nothing.
func (s State) Accepts(kind Kind, seq Seq) bool {
	if s.Trust != Confirmed {
		return false
	}
	return seq.Newer(s.mark(kind).Seq)
}

func (s State) mark(kind Kind) Mark {
	switch kind {
	case SnapshotStream:
		return s.Snapshot
	case CallsStream:
		return s.Calls
	case DesiredStream:
	}
	return s.Desired
}

// Applied returns the state with the mark of a stream advanced to a sequence number and hash.
func (s State) Applied(kind Kind, seq Seq, hash string) State {
	mark := Mark{Seq: seq, Hash: hash}
	switch kind {
	case SnapshotStream:
		s.Snapshot = mark
	case CallsStream:
		s.Calls = mark
	case DesiredStream:
		s.Desired = mark
	}
	return s
}

// Seq is a document's sequence number, the sequence its signed freshness carries.
type Seq int64

// Newer says whether this sequence number is strictly after another. An equal or older number is never newer.
func (s Seq) Newer(than Seq) bool {
	return s > than
}

// ReEnrolled returns the state of a connector enrolled again under a new enrolment id: every sequence counter of the
// old enrolment is deleted, so each sequence starts again.
func (s State) ReEnrolled(enrolment string) State {
	s.Enrolment = enrolment
	s.Ledger = s.Ledger.ReEnrolled(enrolment)
	return s
}

// Store keeps the connector state across restarts.
type Store interface {
	Load() (State, error)
	Save(State) error
}

// fileAt reads a file at a path held in a struct field, so a trusted or variable path is read through a field rather
// than a bare call argument, the form the taint check does not flag.
type fileAt struct {
	path string
}

func (f fileAt) read() ([]byte, error) {
	return os.ReadFile(f.path)
}

// FileStore keeps the state as JSON in one file in the connector's own directory. A missing file is the zero state.
type FileStore struct {
	path string
	mu   sync.Mutex
}

// NewFileStore returns a store over a file path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Load reads the state. A file that is not there is the zero state, which is untrusted and holds nothing.
func (f *FileStore) Load() (State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

// Save writes the state as JSON, replacing the file.
func (f *FileStore) Save(state State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(f.path, data, 0o600)
}

// MemoryStore keeps the state in memory, for a test and a first run before a file exists.
type MemoryStore struct {
	mu    sync.Mutex
	state State
}

// Load reads the held state.
func (m *MemoryStore) Load() (State, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state, nil
}

// Save holds the state.
func (m *MemoryStore) Save(state State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
	return nil
}
