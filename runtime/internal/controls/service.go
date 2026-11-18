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
	// Release resumes held runs, the ones named or every one when none is named, and gives how many.
	Release(ids []string, who string) (int, error)
	// Cancel ends held runs as Stop does, the ones named or every one when none is named, and gives how many.
	Cancel(ids []string, who string) (int, error)
}

// Clock reads the time a control is applied at.
type Clock interface {
	Now() time.Time
}

// Service applies controls and answers each choke point's verdict.
type Service struct {
	store   store.Controls
	clock   Clock
	table   Table
	effects Effects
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
