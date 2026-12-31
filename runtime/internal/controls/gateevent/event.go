// Package gateevent is the one event a location gate's driver invokes an environment's function with to reach the run
// database: raise or release an emergency stop, wake the database, or read what waiting runs need. The connector holds
// no database credential, so the function's own guard does each of them on its own store. It uses the standard library
// alone, so the bootstrap and the driver both read it.
package gateevent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Mark is the value of the event's baori key, which tells it from the driver's warm-up ping.
const Mark = "control"

// The controls an event may name.
const (
	RaiseStop    = "emergency_stop.raise"
	ReleaseStop  = "emergency_stop.release"
	WakeDatabase = "run_database.wake"
	ReadPins     = "pinned_runs.read"
	SetFolders   = "lifecycle.set"
	ChoosePins   = "pinned_runs.choose"
	PullRelease  = "release.pull"
)

// Whose signature the gate checked before it sent the event.
const (
	SignerEgret  = "egret"
	SignerPerson = "person"
)

// LeastDays and MostDays bound how long a location gate keeps run folders after their run is resolved.
const (
	LeastDays = 14
	MostDays  = 30
)

// What a person chooses for the waiting runs of one release.
const (
	Keep   = "keep"
	Cancel = "cancel"
)

// OlderReleases is how many releases beside the live one may hold runs that are not finished. Each one a person keeps
// makes room for one more, to MostOlder.
const (
	OlderReleases = 5
	MostOlder     = 10
)

// whoLimit bounds the name of who asked, which the controls page shows.
const whoLimit = 200

// How the cap stands in an answer. Empty means the guard has no cap to move.
const (
	CapacityLowered  = "lowered"
	CapacityRestored = "restored"
	CapacityFailed   = "failed"
)

// ErrRefused marks an event the guard does nothing for.
var ErrRefused = errors.New("the control event is refused")

// Event is one control: which, whose signature the gate checked, who the record names, and when it was asked.
type Event struct {
	Baori   string `json:"baori"`
	Control string `json:"control"`
	Signer  string `json:"signer"`
	Who     string `json:"who"`
	At      string `json:"at"`
	// Issued is when the person signed the release of an emergency stop, for ReleaseStop alone.
	Issued string `json:"issued_at,omitempty"`
	// Earlier is the cap on running copies before the stop, -1 for none; nil when the driver could not read it.
	Earlier *int `json:"earlier_cap,omitempty"`
	// Capped says the driver has lowered or put back the cap itself.
	Capped bool `json:"capped,omitempty"`
	// Days is how long run folders are kept, for SetFolders alone.
	Days int `json:"run_folder_days,omitempty"`
	// Release is the release a person chooses for or pulled, and Choice what is chosen for its waiting runs, for
	// ChoosePins alone.
	Release string `json:"release_digest,omitempty"`
	Choice  string `json:"choice,omitempty"`
}

// New is the event of a control, asked at a time.
func New(control, signer, who string, at time.Time) Event {
	return Event{Baori: Mark, Control: control, Signer: signer, Who: who, At: at.UTC().Format(time.RFC3339)}
}

// Read reads an event and refuses one with a field it does not know, a control or signer that is none, no name or
// time, or a release no person signed.
func Read(raw []byte) (Event, error) {
	var event Event
	from := json.NewDecoder(bytes.NewReader(raw))
	from.DisallowUnknownFields()
	if err := from.Decode(&event); err != nil || from.More() || event.Baori != Mark {
		return Event{}, fmt.Errorf("%w: it is not a control event", ErrRefused)
	}
	return event, event.check()
}

func (e Event) check() error {
	_, badTime := time.Parse(time.RFC3339, e.At)
	known := []string{RaiseStop, ReleaseStop, WakeDatabase, ReadPins, SetFolders, ChoosePins, PullRelease}
	if !slices.Contains(known, e.Control) {
		return fmt.Errorf("%w: it names no control the guard knows", ErrRefused)
	}
	switch {
	case e.Signer != SignerEgret && e.Signer != SignerPerson:
		return fmt.Errorf("%w: it does not say whose signature was checked", ErrRefused)
	case e.Who == "" || len(e.Who) > whoLimit || badTime != nil:
		return fmt.Errorf("%w: it does not say who asked and when", ErrRefused)
	}
	return e.fits()
}

// fits says whether the event holds what its control needs and nothing another control needs.
func (e Event) fits() error {
	person := e.Signer == SignerPerson
	switch {
	case e.Control == ReleaseStop && !person:
		return fmt.Errorf("%w: only a person releases an emergency stop", ErrRefused)
	case e.Control == ChoosePins && !person:
		return fmt.Errorf("%w: only a person chooses for waiting runs", ErrRefused)
	case e.Control == PullRelease && !person:
		return fmt.Errorf("%w: only a person pulls a release", ErrRefused)
	case !e.issuedFits():
		return fmt.Errorf("%w: a release says when it was signed, and nothing else does", ErrRefused)
	case !e.choiceFits():
		return fmt.Errorf("%w: it does not say what to do with which release", ErrRefused)
	case !e.daysFit():
		return fmt.Errorf("%w: run folders are kept 14 to 30 days", ErrRefused)
	}
	return nil
}

// issuedFits says whether the event names when it was signed as it should: a release does, and no other control.
func (e Event) issuedFits() bool {
	if e.Control != ReleaseStop {
		return e.Issued == ""
	}
	_, err := time.Parse(time.RFC3339, e.Issued)
	return err == nil
}

func (e Event) choiceFits() bool {
	switch e.Control {
	case ChoosePins:
		return e.Release != "" && (e.Choice == Keep || e.Choice == Cancel)
	case PullRelease:
		return e.Release != "" && e.Choice == ""
	}
	return e.Release == "" && e.Choice == ""
}

// daysFit says whether the event names days as it should: 14 to 30 when it sets them, and none otherwise.
func (e Event) daysFit() bool {
	if e.Control != SetFolders {
		return e.Days == 0
	}
	return e.Days >= LeastDays && e.Days <= MostDays
}

// Answer is what a control did: the control in force after it, whether it was so before, how many runs still run
// after a raise, how the cap stands and what it was before the stop, and what waiting runs need after a read, as
// pinned-runs.json.
type Answer struct {
	Control string `json:"control"`
	InForce string `json:"in_force"`
	Already bool   `json:"already,omitempty"`
	// Old says nothing was done, as the release was signed before the stop in force began.
	Old      bool            `json:"signed_before,omitempty"`
	Running  int             `json:"running"`
	Capacity string          `json:"capacity,omitempty"`
	Earlier  *int            `json:"earlier_cap,omitempty"`
	Pins     json.RawMessage `json:"pinned_runs,omitempty"`
	// Days are the days set for run folders now, and DaysInForce the longer of them and the signed plans'.
	Days        int `json:"run_folder_days,omitempty"`
	DaysInForce int `json:"run_folder_days_in_force,omitempty"`
	// Full says no release more can be kept. Ended is how many waiting runs a cancel ended, Stays the runs it left
	// because a write of theirs has no known outcome, and More that others were not reached yet.
	Full  bool     `json:"full,omitempty"`
	Ended int      `json:"runs_ended,omitempty"`
	Stays []string `json:"runs_left,omitempty"`
	More  bool     `json:"more,omitempty"`
}
