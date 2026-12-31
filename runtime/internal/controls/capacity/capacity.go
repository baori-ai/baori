// Package capacity is the second half of an emergency stop on AWS: the cap on the function's running copies. The flag
// comes first and refuses new runs by itself; then the cap goes down to what the console and the runs still running
// need, and back to what it was before the flag is cleared. The console stays reachable all the time.
package capacity

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ConsoleLanes are the copies the console, its sign-in and its controls keep during an emergency stop, and RunLanes
// what each run still running gets on top until it reaches its checkpoint.
const (
	ConsoleLanes = 10
	RunLanes     = 8
)

// Uncapped is the earlier cap of a function that had none.
const Uncapped = -1

// The states of the cap while an emergency stop is in force.
const (
	Lowered       = "lowered"
	NotLowered    = "notLowered"
	RestoreFailed = "restoreFailed"
)

// callLimit bounds one change of the cap with its notes, so a slow answer never holds the console.
const callLimit = 10 * time.Second

// ErrUnknown marks a cap left as it is because nobody said what it was, so a release could not put it back.
var ErrUnknown = errors.New("the capacity was not lowered: the cap that was there before is not known")

// ErrRefused marks a change of the cap that the cloud answered it did not make. A failure without it says nothing of
// what became of the cap.
var ErrRefused = errors.New("the capacity was not changed")

// Target is the cap during an emergency stop with that many runs running, never above the cap that was there before.
func Target(earlier, running int) int {
	lanes := ConsoleLanes + RunLanes*running
	if earlier == Uncapped {
		return lanes
	}
	return min(lanes, earlier)
}

// Note is what is kept of the cap while a stop is in force: the cap before it, if known, its state and the cap now.
type Note struct {
	Earlier int
	Known   bool
	State   string
	// Lanes is the cap the guard set last, 0 when it set none. With NotLowered it is a cap AWS never answered for, so it
	// may be set.
	Lanes int
}

// Notes keeps the one note.
type Notes interface {
	Load(ctx context.Context) (Note, bool, error)
	Keep(ctx context.Context, note Note) error
	Mark(ctx context.Context, state string, lanes int) error
	Clear(ctx context.Context) error
}

// Lanes sets the cap on the function's own running copies. An error matches ErrRefused only when nothing was changed.
type Lanes interface {
	Set(ctx context.Context, lanes int) error
	Clear(ctx context.Context) error
}

// Stop is the cap of one guard's function during an emergency stop. Running counts the runs still running.
type Stop struct {
	Notes   Notes
	Lanes   Lanes
	Running func() (int, error)
}

func limited() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), callLimit)
}

// State is the state of the cap, NotLowered when there is no note of it or it cannot be read.
func (s *Stop) State() string {
	ctx, cancel := limited()
	defer cancel()
	note, found, err := s.Notes.Load(ctx)
	if err != nil || !found {
		return NotLowered
	}
	return note.State
}

// Earlier is the cap that was there before the stop, nil when it is not known.
func (s *Stop) Earlier() *int {
	ctx, cancel := limited()
	defer cancel()
	note, _, err := s.Notes.Load(ctx)
	if err != nil || !note.Known {
		return nil
	}
	return &note.Earlier
}

// Lower sets the cap for a stop whose flag is raised. A fresh stop notes the earlier cap it is given; a repeated one
// keeps the cap noted first, as the cap read now may be the lowered one. With done the gate has set the cap itself and
// only the note changes.
func (s *Stop) Lower(earlier *int, fresh, done bool) error {
	ctx, cancel := limited()
	defer cancel()
	note, err := s.noted(ctx, earlier, fresh)
	switch {
	case err != nil:
		return fmt.Errorf("noting the capacity before the stop: %w", err)
	case done:
		return s.Notes.Mark(ctx, Lowered, 0)
	case !note.Known:
		return ErrUnknown
	}
	running, err := s.Running()
	if err != nil {
		return err
	}
	lanes := Target(note.Earlier, running)
	if err := s.Notes.Mark(ctx, Lowered, lanes); err != nil {
		return err
	}
	if err := s.Lanes.Set(ctx, lanes); err != nil {
		if errors.Is(err, ErrRefused) {
			lanes = 0
		}
		return errors.Join(fmt.Errorf("lowering the capacity: %w", err), s.closing(NotLowered, lanes))
	}
	return nil
}

// closing notes what became of a change of the cap, with time of its own: the change may have used up all it had.
func (s *Stop) closing(state string, lanes int) error {
	ctx, cancel := limited()
	defer cancel()
	return s.Notes.Mark(ctx, state, lanes)
}

// noted is the note of a stop: a new one for a fresh stop or a cap nobody knew before, else the one kept first.
func (s *Stop) noted(ctx context.Context, earlier *int, fresh bool) (Note, error) {
	note, found, err := s.Notes.Load(ctx)
	if !fresh && (err != nil || (found && note.Known)) {
		return note, err
	}
	note = Note{State: NotLowered}
	if earlier != nil {
		note.Earlier, note.Known = *earlier, true
	}
	return note, s.Notes.Keep(ctx, note)
}

// Settle brings a lowered cap down to what the console needs once no run is running. A release that came meanwhile
// wins: its cap is put back.
func (s *Stop) Settle() error {
	ctx, cancel := limited()
	defer cancel()
	note, found, err := s.Notes.Load(ctx)
	lanes := Target(note.Earlier, 0)
	if err != nil || !found || note.State != Lowered || note.Lanes == lanes {
		return err
	}
	if running, err := s.Running(); err != nil || running > 0 {
		return err
	}
	if err := s.Lanes.Set(ctx, lanes); err != nil {
		return fmt.Errorf("lowering the capacity: %w", err)
	}
	return s.settled(ctx, note.Earlier, lanes)
}

// settled marks the cap just set, or puts the earlier one back when the stop was released meanwhile.
func (s *Stop) settled(ctx context.Context, earlier, lanes int) error {
	now, found, err := s.Notes.Load(ctx)
	switch {
	case err != nil:
		return err
	case found && now.State == Lowered:
		return s.Notes.Mark(ctx, Lowered, lanes)
	}
	return s.put(ctx, earlier)
}

// Restore puts back the cap that was there before the stop, or the one given when the guard noted none. With neither
// nothing was lowered, so nothing is put back. A cap that is noted as not lowered is put back too, in case AWS took a
// change it never answered, but AWS refusing that is no reason to keep the stop, unless the note says AWS may have
// taken one. The note says the cap is not back from before the change until AWS took it, so nothing that cuts the
// change short makes the next undo call it done.
func (s *Stop) Restore(earlier *int) error {
	ctx, cancel := limited()
	defer cancel()
	note, found, err := s.Notes.Load(ctx)
	if err != nil {
		return err
	}
	needed := earlier != nil || (found && (note.State != NotLowered || note.Lanes != 0))
	if note.Known {
		earlier = &note.Earlier
	}
	if earlier == nil {
		return nil
	}
	if !needed {
		_ = s.put(ctx, *earlier)
		return nil
	}
	if err = s.Notes.Mark(ctx, RestoreFailed, 0); err == nil {
		err = s.put(ctx, *earlier)
	}
	if err != nil {
		return fmt.Errorf("putting the capacity back: %w", err)
	}
	return s.closing(NotLowered, 0)
}

func (s *Stop) put(ctx context.Context, earlier int) error {
	if earlier == Uncapped {
		return s.Lanes.Clear(ctx)
	}
	return s.Lanes.Set(ctx, earlier)
}

// Forget drops the note once the stop is released.
func (s *Stop) Forget() error {
	ctx, cancel := limited()
	defer cancel()
	return s.Notes.Clear(ctx)
}
