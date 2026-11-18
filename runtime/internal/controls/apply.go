package controls

import (
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Request is one control, undo, release or cancel, with who asked, the reason, and the revision of the state they
// read; a negative revision takes the state in force.
type Request struct {
	Action   string
	Who      string
	Reason   string
	Revision int64
	// Runs names the held runs a release or cancel acts on; empty is every held run.
	Runs []string
}

// moves gives the state each allowed move leads to, by the state in force.
func moves() map[string]map[string]string {
	return map[string]map[string]string{
		store.ControlNone: {
			store.ControlPause: store.ControlPause, store.ControlStop: store.ControlStop,
			store.ControlEmergencyStop: store.ControlEmergencyStop,
		},
		store.ControlPause: {
			store.ControlUnpause: store.ControlNone, store.ControlStop: store.ControlStop,
			store.ControlEmergencyStop: store.ControlEmergencyStop,
		},
		store.ControlStop: {
			store.ControlUndoStop: store.ControlNone, store.ControlEmergencyStop: store.ControlEmergencyStop,
		},
		store.ControlEmergencyStop: {store.ControlUndoEmergencyStop: store.ControlNone},
	}
}

// Apply applies a control or an undo from the state the caller read, records it in the same write, and then brings
// the runs in line with it. A move not allowed or from a stale state is refused and recorded.
func (s *Service) Apply(req Request) (store.ControlState, error) {
	if req.Action == store.ControlRelease || req.Action == store.ControlCancel {
		return s.held(req)
	}
	held, err := s.State()
	if err != nil {
		return store.ControlState{}, fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	next, allowed := moves()[held.Action][req.Action]
	if !allowed || (req.Revision >= 0 && req.Revision != held.Revision) {
		return held, s.refuse(req, held, s.notAllowed(req.Action, held))
	}
	now := s.clock.Now()
	state := store.ControlState{
		Action: next, Revision: held.Revision + 1, Who: req.Who, At: now, Reason: Clean(req.Reason),
	}
	if next == store.ControlNone {
		state.Who, state.At, state.Reason = "", time.Time{}, ""
	}
	saved, err := s.store.SetControl(state, s.record(req, held, store.ControlApplied))
	if errors.Is(err, store.ErrStaleControl) {
		return saved, s.refuse(req, saved, s.notAllowed(req.Action, saved))
	}
	if err != nil {
		return held, fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	return saved, s.settle()
}

// Refuse records an attempt refused before it reached the state, such as one with no permission, and gives the
// refusal.
func (s *Service) Refuse(req Request, why string) error {
	held, err := s.State()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	return s.refuse(req, held, why)
}

func (s *Service) refuse(req Request, held store.ControlState, why string) error {
	record := s.record(req, held, store.ControlRefused)
	record.Why = why
	if err := s.store.RecordControl(record); err != nil {
		return fmt.Errorf("recording a refused control: %w", err)
	}
	return &RefusedError{Sentence: why}
}

func (s *Service) record(req Request, held store.ControlState, outcome string) store.ControlRecord {
	return store.ControlRecord{
		Action: req.Action, Outcome: outcome, Who: req.Who, At: s.clock.Now(), Before: held.Action,
		Reason: Clean(req.Reason),
	}
}

func (s *Service) notAllowed(action string, held store.ControlState) string {
	if held.Action == store.ControlNone {
		return fmt.Sprintf("No control is in force, so %s cannot be applied.", s.table.Name(action))
	}
	return fmt.Sprintf("%s is in force, applied by %s at %s, so %s cannot be applied.", s.table.Name(held.Action),
		held.Who, held.At.UTC().Format(time.RFC3339), s.table.Name(action))
}

func (s *Service) settle() error {
	if s.effects == nil {
		return nil
	}
	if err := s.effects.Enforce(); err != nil {
		return fmt.Errorf("%w: bringing the runs in line with the control: %w", ErrUnsettled, err)
	}
	return nil
}

// held releases or cancels held runs. A release waits for Undo emergency stop; a cancel may come at any time.
func (s *Service) held(req Request) (store.ControlState, error) {
	held, err := s.State()
	if err != nil {
		return store.ControlState{}, fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	if req.Action == store.ControlRelease && held.Action == store.ControlEmergencyStop {
		return held, s.refuse(req, held, s.notAllowed(req.Action, held))
	}
	if s.effects == nil {
		return held, s.refuse(req, held, "This guard runs no engine, so it holds no runs to release or cancel.")
	}
	act := map[string]func([]string, string) (int, error){
		store.ControlRelease: s.effects.Release, store.ControlCancel: s.effects.Cancel,
	}[req.Action]
	count, err := act(req.Runs, req.Who)
	record := s.record(req, held, store.ControlApplied)
	record.Runs = count
	return held, errors.Join(err, s.store.RecordControl(record))
}
