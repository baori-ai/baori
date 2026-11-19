package checkback

import (
	"context"
	"errors"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// Answer gives a finding to its step through first answer wins.
type Answer = func(ref tickets.Ref, payload any) (bool, error)

// Reminders is what the engine gives check-back reminders: the worker of a generation, the model connections that own
// a callback step's check, the two first answer wins paths, the ticket address, the clock, a way to run work once the
// run's lock is free, the log of what failed later, the wake arming, and the keyed step reads.
type Reminders struct {
	WorkerAt func(generation int) (Checker, bool)
	Own      func(res store.StepResult) Checker
	Ticket   Answer
	Callback Answer
	// Tickets mints the address of a step's ticket; nil gives none.
	Tickets interface{ Mint(ref tickets.Ref) string }
	Now     func() time.Time
	Spawn   func(do func(context.Context))
	Failed  func(runID, what string, err error)
	Arm     func(runID string, found ...Wake)
	Steps   Steps
	Lock    func(runID string) func()
	Lag     time.Duration
}

// Wake is one wake a reminder arms.
type Wake = wakes.Wake

// checking gives the reminder runner over a worker's check and the two answer paths.
func (m Reminders) checking(worker Checker, ticket, callback Answer) Checking {
	c := Checking{Worker: worker, Answer: ticket, Now: m.Now, Own: m.Own, Callback: callback}
	if m.Tickets != nil {
		c.Mint = m.Tickets.Mint
	}
	return c
}

// later answers a finding once the run's lock is free, logging what could not be given.
func (m Reminders) later(answer Answer) Answer {
	return func(ref tickets.Ref, payload any) (bool, error) {
		m.Spawn(func(context.Context) {
			_, err := answer(ref, payload)
			m.Failed(ref.RunID, "a check-back answer could not be given to its run", err)
		})
		return true, nil
	}
}

// FireDue fires the due reminders of a waiting run, called under its lock: a finished job is answered through first
// answer wins once the lock is free, and a job not ready keeps exactly one next reminder. A check that fails is
// logged, and the next reminder is armed all the same.
func (m Reminders) FireDue(run store.Run, saved []store.StepResult, now time.Time,
	save func(string, store.StepResult),
) {
	worker, _ := m.WorkerAt(run.Worker)
	c := m.checking(worker, m.later(m.Ticket), m.later(m.Callback))
	for _, res := range Due(saved, now) {
		next, err := c.Fire(context.Background(), Reminder{
			Agent: run.Agent, Result: res, Input: res.Input, Every: EveryOf(res),
		})
		if errors.Is(err, ErrNoCheck) {
			continue
		}
		save(res.Path, next)
		m.Arm(run.ID, Wakes(run.ID, []store.StepResult{next}, m.Lag)...)
		m.Failed(run.ID, "a check-back reminder could not ask its check", err)
	}
}

// Remind runs the reminder a wake names from one keyed read of its step, never loading the whole run.
func (m Reminders) Remind(ctx context.Context, key wakes.StepKey) error {
	keyed := Keyed{
		Checking: m.checking(nil, m.Ticket, m.Callback), Steps: m.Steps, Lock: m.Lock, Lag: m.Lag,
		WorkerAt: m.WorkerAt, Arm: func(found ...wakes.Wake) { m.Arm(key.Run, found...) },
	}
	return keyed.Remind(ctx, key)
}

// Within gives the check of the worker of a generation, when that worker runs one.
func Within[W any](at func(generation int) W) func(generation int) (Checker, bool) {
	return func(generation int) (Checker, bool) {
		checker, ok := any(at(generation)).(Checker)
		return checker, ok
	}
}
