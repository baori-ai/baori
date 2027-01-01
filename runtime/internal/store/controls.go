package store

import (
	"encoding/json"
	"errors"
	"time"
)

// The control states a guard store is in. ControlNone is no control in force.
const (
	ControlNone          = "none"
	ControlPause         = "pause"
	ControlStop          = "stop"
	ControlEmergencyStop = "emergencyStop"
)

// The undoes, and what the release screen does to held runs, as their records name them.
const (
	ControlUnpause           = "unpause"
	ControlUndoStop          = "undoStop"
	ControlUndoEmergencyStop = "undoEmergencyStop"
	ControlRelease           = "release"
	ControlCancel            = "cancel"
)

// The outcomes a record of controls holds.
const (
	ControlApplied = "applied"
	ControlRefused = "refused"
)

// ErrStaleControl marks a control written from a state that another caller changed since it was read.
var ErrStaleControl = errors.New("the control state changed since it was read")

// ControlState is the one control in force on a store: its action, who applied it, when, and the reason given. The
// revision counts every change, so a write from a stale read is refused.
type ControlState struct {
	Action   string    `json:"action"`
	Revision int64     `json:"revision"`
	Who      string    `json:"who,omitempty"`
	At       time.Time `json:"at,omitzero"`
	Reason   string    `json:"reason,omitempty"`
}

// ControlRecord is one line of the record of controls: an applied control, an undo, a release or cancel of held runs,
// or a refused attempt, with the state it was tried from. Seq orders the records; the store gives it.
type ControlRecord struct {
	Seq     int64     `json:"seq"`
	Action  string    `json:"action"`
	Outcome string    `json:"outcome"`
	Who     string    `json:"who"`
	At      time.Time `json:"at"`
	Before  string    `json:"before"`
	Reason  string    `json:"reason,omitempty"`
	// Why is the sentence a refused attempt was given.
	Why string `json:"why,omitempty"`
	// Runs counts the held runs an applied release or cancel moved; zero says it reached none, and is written too.
	Runs int `json:"runs,omitempty"`
	// Named holds the runs a release or cancel named, in the order given; empty says it was for every held run.
	Named []string `json:"named,omitempty"`
}

// counted tells whether the record is one of an applied release or cancel, which always says how many runs moved.
func (r ControlRecord) counted() bool {
	return r.Outcome == ControlApplied && (r.Action == ControlRelease || r.Action == ControlCancel)
}

// MarshalJSON writes the count of an applied release or cancel also when it is zero, and no zero for other records.
func (r ControlRecord) MarshalJSON() ([]byte, error) {
	type plain ControlRecord
	written := struct {
		plain
		Runs  *int     `json:"runs,omitempty"`
		Named []string `json:"named,omitempty"`
	}{plain: plain(r), Named: r.Named}
	if r.Runs != 0 || r.counted() {
		written.Runs = &r.Runs
	}
	return json.Marshal(written)
}

// Controls keeps the control state of a store and its record, append-only, for as long as the store exists.
type Controls interface {
	// Control reads the control state in force: a store that never had one is at none, revision zero.
	Control() (ControlState, error)
	// SetControl writes next as the state and appends its record in one transaction, only while the stored revision is
	// next's revision less one. Otherwise it writes nothing and gives ErrStaleControl with the state in force.
	SetControl(next ControlState, record ControlRecord) (ControlState, error)
	// RecordControl appends a record that changes no state, such as a refused attempt.
	RecordControl(record ControlRecord) error
	// ControlRecords lists the newest records, newest first, at most limit.
	ControlRecords(limit int) ([]ControlRecord, error)
	// ShiftApproval moves the deadline, reminders and escalation of a pending approval on by a duration, as a released
	// run's deadlines continue from the time they had left.
	ShiftApproval(id string, by time.Duration) (Approval, error)
	// CloseApproval moves a pending approval to expired whatever its deadline, as when Stop ends its run, so it leaves
	// the pending list and no reminder or escalation acts on it. It tells whether this call closed it.
	CloseApproval(id string) (Approval, bool, error)
}

// Stale tells whether next is not the move after the state in force.
func Stale(held ControlState, next ControlState) bool {
	return next.Revision != held.Revision+1
}
