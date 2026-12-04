package slowtool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// Batch bounds how many runs, or held answers, one page of a Resume pass reads.
const Batch = 100

// Answering is what the engine gives the ticket answers: its store and clock, how it delivers an event to a waiting
// step, whether a run is free of every drive, and how it drives one again.
type Answering struct {
	Store   store.Store
	Now     func() time.Time
	Deliver func(runID, event string, payload any) error
	Free    func(runID string) bool
	Drive   func(runID string)
	// Keeps tells whether an answer is kept and not delivered now, as under Pause and Emergency stop. Nil keeps none.
	Keeps func() bool
	// Early gives a held early event to its run again, as the resume pass does with held ticket answers, naming the
	// held row so it is never held a second time.
	Early func(d earlyevent.Delivery) (earlyevent.Delivered, error)
	// Failed hears of a held answer a pass could not give to its run; the pass goes on with the next.
	Failed func(runID string, err error)
	// models lets an answer reach an AI step parked on a model callback; only Callback sets it, so the ticket route,
	// which answers through Answer, never reaches an AI step.
	models bool
}

// Callback takes a model callback's answer, fetched from its provider by the response id its parked AI step saved,
// through the same first answer wins as a ticket answer. The engine checks the answer as it delivers it.
func (a Answering) Callback(ref tickets.Ref, payload any) (bool, error) {
	a.models = true
	return a.Answer(ref, payload)
}

// Answer takes an answer that opened its ticket. It is refused with its failing field paths when the slow tool's
// output schema refuses it; otherwise the first answer of the step attempt is kept and delivered, now when the step
// waits, or once it parks. It says whether this answer was the first.
func (a Answering) Answer(ref tickets.Ref, payload any) (bool, error) {
	if kept, found, err := a.kept(ref); err != nil || found {
		return false, errors.Join(err, Differs(kept.Payload, payload))
	}
	step, err := a.slowStep(ref)
	if err != nil {
		return false, err
	}
	if step.Kind == plan.KindAI {
		step = &plan.Step{}
	}
	if fields, err := refused(step.Output, payload); err != nil || len(fields) > 0 {
		return false, errors.Join(err, refusal(fields))
	}
	held := store.TicketAnswer{RunID: ref.RunID, Path: ref.Path, Attempt: ref.Attempt, Payload: payload, At: a.Now()}
	first, saved, err := a.Store.SaveTicketAnswer(held)
	if err != nil {
		return false, fmt.Errorf("keeping a ticket answer of run %s: %w", ref.RunID, err)
	}
	if !saved {
		return false, Differs(first.Payload, payload)
	}
	return true, a.deliver(first)
}

// Differs refuses an answer that differs from the one its parked step kept first, naming that the first answer
// won; the same answer again is no error, so its sender is told what the first sender was.
func Differs(first, again any) error {
	one, err := json.Marshal(first)
	other, otherErr := json.Marshal(again)
	if err != nil || otherErr != nil || !bytes.Equal(one, other) {
		return tickets.ErrAnswered
	}
	return nil
}

func refusal(fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	return &tickets.Refused{Fields: fields}
}

// kept gives the answer of the ticket's step attempt kept already, whatever became of the run since, so a repeat is
// told it was received and a different answer that the first one won.
func (a Answering) kept(ref tickets.Ref) (store.TicketAnswer, bool, error) {
	answers, err := a.Store.TicketAnswers(ref.RunID)
	if err != nil {
		return store.TicketAnswer{}, false, fmt.Errorf("reading the ticket answers of run %s: %w", ref.RunID, err)
	}
	at := slices.IndexFunc(answers, func(seen store.TicketAnswer) bool {
		return seen.Path == ref.Path && seen.Attempt == ref.Attempt
	})
	if at < 0 {
		return store.TicketAnswer{}, false, nil
	}
	return answers[at], true, nil
}

// slowStep finds the slow step a ticket answers, in a run that has not ended, whose attempt is the step's current one.
func (a Answering) slowStep(ref tickets.Ref) (*plan.Step, error) {
	run, steps, err := a.Store.LoadRun(ref.RunID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, tickets.ErrGone
	}
	if err != nil {
		return nil, fmt.Errorf("loading run %s: %w", ref.RunID, err)
	}
	top, err := plan.Decode(bytes.NewReader(run.Plan))
	if err != nil {
		return nil, fmt.Errorf("reading the plan of run %s: %w", ref.RunID, err)
	}
	var found *plan.Step
	plan.Walk(top, func(path string, s *plan.Step) {
		if path == ref.Path && a.answers(s) {
			found = s
		}
	})
	if found == nil || stepplan.Final(run.Status) || !current(steps, ref) {
		return nil, tickets.ErrGone
	}
	return found, nil
}

// answers tells whether a step takes answers this way: a slow tool always, an AI step only through Callback.
func (a Answering) answers(s *plan.Step) bool {
	return s.Slow || a.models && s.Kind == plan.KindAI
}

// current tells whether a ticket's attempt is the one its step waits on, or one still running before it parks: the
// step has no result yet, or only one of an earlier attempt. A step that ended, or waits on another attempt, is not.
func current(steps []store.StepResult, ref tickets.Ref) bool {
	at := slices.IndexFunc(steps, func(saved store.StepResult) bool { return saved.Path == ref.Path })
	if at < 0 {
		return true
	}
	saved := steps[at]
	if saved.Status == events.StatusWaiting {
		return saved.Awaiting == Event(ref.Path, ref.Attempt)
	}
	return saved.Attempt < ref.Attempt
}

// refused gives the field paths an output schema refuses in a value, none when it fits or there is no schema.
func refused(output json.RawMessage, value any) ([]string, error) {
	if len(output) == 0 {
		return nil, nil
	}
	compiled, err := schema.Compile("", output)
	if err != nil {
		return nil, fmt.Errorf("reading the output schema: %w", err)
	}
	fields := []string{}
	for _, problem := range compiled.Validate(value) {
		fields = append(fields, "/"+trimmed(problem.Pointer))
	}
	return fields, nil
}

func trimmed(pointer string) string {
	if len(pointer) > 0 && pointer[0] == '/' {
		return pointer[1:]
	}
	return pointer
}

func (a Answering) deliver(answer store.TicketAnswer) error {
	if a.Keeps != nil && a.Keeps() {
		return nil
	}
	if _, early := earlyevent.Event(answer.Path); early {
		_, err := a.Early(earlyevent.Again(answer))
		return err
	}
	return a.Deliver(answer.RunID, Event(answer.Path, answer.Attempt), answer.Payload)
}

// Redeliver gives a run its kept ticket answers not yet delivered. A step that waits for one takes it; one that took
// it already waits for nothing, so nothing changes.
func (a Answering) Redeliver(runID string) error {
	answers, err := a.Store.TicketAnswers(runID)
	if err != nil {
		return fmt.Errorf("reading the ticket answers of run %s: %w", runID, err)
	}
	found := []error{}
	for _, answer := range answers {
		if !answer.Delivered {
			found = append(found, a.deliver(answer))
		}
	}
	return errors.Join(found...)
}

// Resume resumes each running run that no guard process drives, so a run whose process died goes on from its record
// once its lease lapsed, and gives each waiting run its kept ticket answers not yet delivered. Both are read a bounded
// page at a time, paging on until none is left, so no run is skipped. An answer that cannot be given is told to
// Failed with its run, and the pass goes on.
func (a Answering) Resume() error {
	if err := a.ResumeRunning(a.Now()); err != nil {
		return err
	}
	return errors.Join(a.redeliverHeld(), earlyevent.Forget(a.Store))
}

// ResumeRunning resumes each running run whose lease lapsed by now and that no guard process drives, a bounded page at
// a time until none is left.
func (a Answering) ResumeRunning(now time.Time) error {
	for after := int64(0); ; {
		lapsed, last, err := a.Store.LapsedRuns(store.RunRunning, now, after, Batch)
		if err != nil {
			return fmt.Errorf("listing the running runs whose lease lapsed: %w", err)
		}
		for _, runID := range lapsed {
			if a.Free(runID) {
				a.Drive(runID)
			}
		}
		if len(lapsed) < Batch {
			return nil
		}
		after = last
	}
}

func (a Answering) redeliverHeld() error {
	for after := (store.TicketAnswer{}); ; {
		held, err := a.Store.UndeliveredAnswers(after, Batch)
		if err != nil {
			return fmt.Errorf("listing the ticket answers not yet delivered: %w", err)
		}
		for _, answer := range held {
			if err := a.deliver(answer); err != nil && a.Failed != nil {
				a.Failed(answer.RunID, err)
			}
		}
		if len(held) < Batch {
			return nil
		}
		after = held[len(held)-1]
	}
}
