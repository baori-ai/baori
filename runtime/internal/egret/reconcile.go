package egret

import "slices"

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

// SyncReport is what every sync reports about the last applied documents: the sequence numbers and the hashes alone.
type SyncReport struct {
	DesiredSeq   Seq    `json:"desired_seq"`
	DesiredHash  string `json:"desired_hash"`
	SnapshotSeq  Seq    `json:"snapshot_seq"`
	SnapshotHash string `json:"snapshot_hash"`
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

// Case is a reconcile case: open when a restored Egret reports a document the connector has no record of applying.
// While a case is open the connector applies nothing wider; a removal re-applies by itself and a widening waits.
type Case struct {
	open bool
}

// Open opens the case.
func (c *Case) Open() {
	c.open = true
}

// Close closes the case once an owner has confirmed.
func (c *Case) Close() {
	c.open = false
}

// IsOpen says whether the case is open.
func (c *Case) IsOpen() bool {
	return c.open
}

// Change is what a new permission snapshot does to the grants: a removal narrows, a widening adds.
type Change int

// The kinds of change a snapshot makes.
const (
	NoChange Change = iota
	Removal
	Widening
)

// Classify says whether a new snapshot removes grants, widens them, or does neither. A snapshot that both adds and
// removes counts as a widening, since it grants something not held before.
func Classify(before, after PermissionSnapshot) Change {
	widened := false
	removed := false
	for _, grant := range after.Grants {
		if !slices.Contains(before.Grants, grant) {
			widened = true
		}
	}
	for _, grant := range before.Grants {
		if !slices.Contains(after.Grants, grant) {
			removed = true
		}
	}
	switch {
	case widened:
		return Widening
	case removed:
		return Removal
	default:
		return NoChange
	}
}

// Admits says whether the connector may apply a change now. A removal re-applies by itself at any time. A widening
// waits for an owner while a case is open; nothing wider is applied until the case is closed.
func (c *Case) Admits(change Change) bool {
	if change == Widening {
		return !c.open
	}
	return true
}
