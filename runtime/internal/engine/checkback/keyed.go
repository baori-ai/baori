package checkback

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Steps is the keyed read and write of one step result, all a reminder wake touches of its run.
type Steps interface {
	Step(runID, path string) (store.StepResult, error)
	SaveStep(runID, path string, r store.StepResult) error
}

// Keyed runs the reminder a check-back wake names from one keyed read of its step, never loading the whole run. Under
// the run's lock it reads the step, asks the check and keeps the next reminder; a finished job is answered once the
// lock is free, through first answer wins.
type Keyed struct {
	Checking
	Steps Steps
	// WorkerAt gives the worker of a generation, and false when it runs no check.
	WorkerAt func(generation int) (Checker, bool)
	Lock     func(runID string) func()
	Arm      func(found ...wakes.Wake)
	// Lag is how long after a reminder's time its wake fires.
	Lag time.Duration
}

type found struct {
	ref     tickets.Ref
	payload any
	owned   bool
}

// Remind runs the reminder of one step attempt. A step gone, ended, of another attempt or not yet due is left as it is.
func (k Keyed) Remind(ctx context.Context, key wakes.StepKey) error {
	unlock := k.Lock(key.Run)
	next, ready, fired, err := k.fire(ctx, key)
	unlock()
	if err != nil || next == nil {
		return err
	}
	if ready == nil {
		k.Arm(Wakes(key.Run, []store.StepResult{*next}, k.Lag)...)
		return fired
	}
	answer := k.Answer
	if ready.owned {
		answer = k.Callback
	}
	_, answered := answer(ready.ref, ready.payload)
	if errors.Is(answered, tickets.ErrAnswered) || errors.Is(answered, tickets.ErrGone) {
		answered = nil
	}
	return errors.Join(fired, answered)
}

// fire reads the step by its key and, when its reminder is due, asks the check and keeps the next reminder. It gives
// no step when nothing was due, and the answer a finished job gave, which the caller applies once the lock is free.
func (k Keyed) fire(ctx context.Context, key wakes.StepKey) (*store.StepResult, *found, error, error) {
	res, err := k.Steps.Step(key.Run, key.Path)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, nil, nil
	}
	if err != nil || len(Due([]store.StepResult{res}, k.Now())) == 0 || attemptOf(res) != key.Attempt {
		return nil, nil, nil, err
	}
	owner := ownerOf(res)
	held := k.Checking
	held.Worker, _ = k.WorkerAt(owner.Worker)
	var ready *found
	keep := func(owned bool) func(tickets.Ref, any) (bool, error) {
		return func(ref tickets.Ref, payload any) (bool, error) {
			ready = &found{ref: ref, payload: payload, owned: owned}
			return true, nil
		}
	}
	held.Answer, held.Callback = keep(false), keep(true)
	next, fired := held.Fire(ctx, Reminder{Agent: owner.Agent, Result: res, Input: res.Input, Every: EveryOf(res)})
	if errors.Is(fired, ErrNoCheck) {
		return nil, nil, nil, nil
	}
	if saved := k.Steps.SaveStep(key.Run, key.Path, next); saved != nil {
		return nil, nil, nil, fmt.Errorf("keeping the next reminder of %s in run %s: %w", key.Path, key.Run, saved)
	}
	return &next, ready, fired, nil
}
