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
	// Earlier is the cap on running copies the location gate read before an emergency stop; nil when nobody read it.
	Earlier *int
	// Capped says the location gate has set the cap itself.
	Capped bool
}

// NotRestored is the sentence of a release refused because the cap could not be put back.
const NotRestored = "The capacity could not be put back, so Emergency stop stays in force. Press Undo emergency " +
	"stop again."

// refusedNames is how many run ids the record keeps of a request refused before it reached the state.
const refusedNames = 20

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
	next, allowed := nextOf(req, held)
	if !allowed {
		return held, s.refuse(req, held, s.notAllowed(req.Action, held))
	}
	if s.restored(req) != nil {
		return held, s.refuse(req, held, NotRestored)
	}
	saved, err := s.store.SetControl(s.stateOf(req, held, next), s.record(req, held, store.ControlApplied))
	if errors.Is(err, store.ErrStaleControl) {
		return saved, s.refuse(req, saved, s.notAllowed(req.Action, saved))
	}
	if err != nil {
		return held, fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	err = s.settle()
	s.followed(req)
	return saved, err
}

// restored puts the cap back before the flag is cleared, so a release that ends half way leaves the stop in force.
func (s *Service) restored(req Request) error {
	if s.capacity == nil || req.Capped || req.Action != store.ControlUndoEmergencyStop {
		return nil
	}
	return s.capacity.Restore(req.Earlier)
}

// SettleCap brings the cap of an emergency stop down to what the console needs once no run is running. With no such
// stop in force, or no cap to move, it does nothing.
func (s *Service) SettleCap() error {
	if s.capacity == nil {
		return nil
	}
	held, err := s.State()
	if err != nil || held.Action != store.ControlEmergencyStop {
		return err
	}
	return s.capacity.Settle()
}

// followed is what the cap does after a control is in force. The flag alone holds the stop, so a cap that failed is
// read from its state and never undoes the control.
func (s *Service) followed(req Request) {
	if s.capacity == nil {
		return
	}
	switch req.Action {
	case store.ControlEmergencyStop:
		_ = s.capacity.Lower(req.Earlier, true, req.Capped)
		s.overtaken(req)
	case store.ControlUndoEmergencyStop:
		_ = s.capacity.Forget()
	}
}

// overtaken puts the cap back when an undo, on this copy or another, ended the stop while the cap went down. One that
// cannot be put back keeps its note, so the next stop and undo still know the cap before it.
func (s *Service) overtaken(req Request) {
	held, err := s.State()
	if err == nil && held.Action != store.ControlEmergencyStop && s.capacity.Restore(req.Earlier) == nil {
		_ = s.capacity.Forget()
	}
}

// nextOf is the state a move leads to, and whether it is allowed from the state in force the caller read.
func nextOf(req Request, held store.ControlState) (string, bool) {
	next, allowed := moves()[held.Action][req.Action]
	return next, allowed && (req.Revision < 0 || req.Revision == held.Revision)
}

// stateOf is the state a move leads to; with no control in force it names nobody.
func (s *Service) stateOf(req Request, held store.ControlState, next string) store.ControlState {
	if next == store.ControlNone {
		return store.ControlState{Action: next, Revision: held.Revision + 1}
	}
	return store.ControlState{
		Action: next, Revision: held.Revision + 1, Who: req.Who, At: s.clock.Now(), Reason: Clean(req.Reason),
	}
}

// Refuse records an attempt refused before it reached the state, such as one with no permission, and gives the
// refusal. Anyone who reaches the guard can send such a request, so its record keeps the first run ids only.
func (s *Service) Refuse(req Request, why string) error {
	held, err := s.State()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotInForce, err)
	}
	req.Runs = req.Runs[:min(len(req.Runs), refusedNames)]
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
		Reason: Clean(req.Reason), Named: named(req),
	}
}

// named gives the runs a release or cancel named, without control characters; none when it was for every held run.
func named(req Request) []string {
	if req.Action != store.ControlRelease && req.Action != store.ControlCancel {
		return nil
	}
	ids := make([]string, 0, len(req.Runs))
	for _, id := range req.Runs {
		ids = append(ids, Clean(id))
	}
	return ids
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
