// Package egret is the outbound-only Egret control-plane connector of the server path (Egret build-brief section 36).
// It enrols with a code and a key pair made on the server, shows two fingerprints a person confirms, signs every
// outbound request with the server key, verifies Egret's signed desired-state documents and permission snapshots
// against pinned keys, refuses anything not newer than the last applied, runs only a closed list of actions, reports
// observed state in codes and numbers alone, and syncs over HTTPS with the interval Egret sets. It reuses
// internal/signing for the JWT verifier and internal/keys for hashing, and the standard library alone otherwise. It is
// separate from the vendor connector in internal/connector.
package egret

import "time"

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
// fingerprints, whether its enrol request was accepted, the last applied mark of the desired state and the permission
// snapshot independently, the signed documents it holds, and whether a reconcile case is open. It lives on durable
// storage, so a restart reads back the last applied marks and never re-accepts an older document. The zero value is
// untrusted and holds nothing.
type State struct {
	Trust               Trust  `json:"trust"`
	Enrolled            bool   `json:"enrolled"`
	ServerKey           string `json:"server_key,omitempty"`
	ServerFingerprint   string `json:"server_fingerprint"`
	DocumentFingerprint string `json:"document_fingerprint"`
	Desired             Mark   `json:"desired"`
	Snapshot            Mark   `json:"snapshot"`
	Calls               Mark   `json:"calls"`
	Rotation            Seq    `json:"rotation"`
	Held                Held   `json:"held"`
	Reconciling         bool   `json:"reconciling"`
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

// Seq is a document's sequence number, built from its issue time so a later document always outranks an earlier one.
type Seq int64

// SeqAt builds the sequence number of a document issued at a time.
func SeqAt(issued time.Time) Seq {
	return Seq(issued.UnixNano())
}

// Newer says whether this sequence number is strictly after another. An equal or older number is never newer.
func (s Seq) Newer(than Seq) bool {
	return s > than
}

// Time reads back the issue time a sequence number was built from.
func (s Seq) Time() time.Time {
	return time.Unix(0, int64(s)).UTC()
}
