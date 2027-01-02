package controls

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// ReasonLimit is the most characters a reason keeps.
const ReasonLimit = 500

// ErrNotInForce marks a control the store did not take: it is not in force and nothing changed.
var ErrNotInForce = errors.New("the control did not take effect")

// ErrUnsettled marks a control in force and recorded whose runs were not all brought in line yet; the sweep finishes
// them, so the caller is told the control took effect, with a warning.
var ErrUnsettled = errors.New("the control is in force, and the sweep will finish bringing the runs in line")

// RefusedError is a control, undo, release or cancel the guard refused, with the sentence the caller reads.
type RefusedError struct {
	Sentence string
}

// Error gives the sentence.
func (e *RefusedError) Error() string {
	return e.Sentence
}

// Effects is what a control does to runs: the engine settles the parked runs column and the runs queued for later,
// and releases or cancels held runs.
type Effects interface {
	// Enforce brings every waiting, parked, queued and held run in line with the control in force.
	Enforce() error
	// Release resumes held runs, the ones named or every one when none is named, and gives how many it moved.
	Release(ids []string, who string) (int, error)
	// Cancel ends held runs as Stop does, the ones named or every one when none is named, and gives how many it ended.
	Cancel(ids []string, who string) (int, error)
}

// Clock reads the time a control is applied at.
type Clock interface {
	Now() time.Time
}

// Capacity is the second half of an emergency stop on a target that caps the guard's running copies.
type Capacity interface {
	// Lower caps the copies once the flag is raised; a fresh stop notes the earlier cap it is given. With done the gate
	// has set the cap itself.
	Lower(earlier *int, fresh, done bool) error
	// Restore puts the earlier cap back before the flag is cleared.
	Restore(earlier *int) error
	// Forget drops what was noted once the stop is released.
	Forget() error
	// Settle brings the cap down to what the console needs once no run is running.
	Settle() error
	// State says how the cap stands, and Earlier the cap that was there before the stop, nil when not known.
	State() string
	Earlier() *int
}

// Service applies controls and answers each choke point's verdict.
type Service struct {
	store   store.Controls
	clock   Clock
	table   Table
	effects Effects
	// capacity is nil on a guard whose target has no cap to lower.
	capacity Capacity
}

// New gives the controls of a store.
func New(s store.Controls, clock Clock) (*Service, error) {
	table, err := Load()
	if err != nil {
		return nil, err
	}
	return &Service{store: s, clock: clock, table: table}, nil
}

// Effect wires what a control does to runs; the engine is built after the service.
func (s *Service) Effect(effects Effects) {
	s.effects = effects
}

// Cap wires the cap an emergency stop lowers.
func (s *Service) Cap(capacity Capacity) {
	s.capacity = capacity
}

// Capacity gives the cap an emergency stop lowers, nil when the target has none.
func (s *Service) Capacity() Capacity {
	return s.capacity
}

// Table gives the B7 table.
func (s *Service) Table() Table {
	return s.table
}

// State reads the control in force.
func (s *Service) State() (store.ControlState, error) {
	held, err := s.store.Control()
	if err != nil {
		return store.ControlState{}, fmt.Errorf("reading the control state: %w", err)
	}
	return held, nil
}

// Verdict reads the control in force and gives what it does to one column now.
func (s *Service) Verdict(column string) (seams.Verdict, error) {
	held, err := s.State()
	if err != nil {
		return seams.Verdict{}, err
	}
	outcome, err := s.table.Outcome(held.Action, column)
	if err != nil {
		return seams.Verdict{}, err
	}
	return seams.Verdict{
		Outcome: outcome, Action: held.Action, Name: s.table.Name(held.Action), Who: held.Who, Reason: held.Reason,
		Sentence: s.sentence(held.Action, outcome),
	}, nil
}

func (s *Service) sentence(action, outcome string) string {
	name := s.table.Name(action)
	row, _ := s.table.Row(action)
	switch outcome {
	case seams.OutcomeQueue:
		return row.Cells[seams.ColumnNewRuns]
	case seams.OutcomeRefuse, seams.OutcomeRefuseAtOnce:
		return fmt.Sprintf("%s is in force on this guard, so this is refused; try again after %s.", name, row.UndoName)
	}
	return ""
}

// Clean gives a reason as plain text: control characters dropped and at most ReasonLimit characters kept.
func Clean(reason string) string {
	kept := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, reason)
	runes := []rune(strings.TrimSpace(kept))
	return string(runes[:min(len(runes), ReasonLimit)])
}
