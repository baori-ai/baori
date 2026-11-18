package slowtool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// Batch bounds how many runs one pass of Resume looks at, of each status.
const Batch = 100

// Answering is what the engine gives the ticket answers: its store and clock, how it delivers an event to a waiting
// step, whether a run is free of every drive, and how it drives one again.
type Answering struct {
	Store   store.Store
	Now     func() time.Time
	Deliver func(runID, event string, payload any) error
	Free    func(runID string) bool
	Drive   func(runID string)
}

// Answer takes an answer that opened its ticket. It is refused with its failing field paths when the slow tool's
// output schema refuses it; otherwise the first answer of the step attempt is kept and delivered, now when the step
// waits, or once it parks. It says whether this answer was the first.
func (a Answering) Answer(ref tickets.Ref, payload any) (bool, error) {
	step, err := a.slowStep(ref)
	if err != nil {
		return false, err
	}
	if fields, err := refused(step.Output, payload); err != nil || len(fields) > 0 {
		return false, errors.Join(err, refusal(fields))
	}
	held := store.TicketAnswer{RunID: ref.RunID, Path: ref.Path, Attempt: ref.Attempt, Payload: payload, At: a.Now()}
	first, saved, err := a.Store.SaveTicketAnswer(held)
	if err != nil {
		return false, fmt.Errorf("keeping a ticket answer of run %s: %w", ref.RunID, err)
	}
	return saved, a.deliver(first)
}

func refusal(fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	return &tickets.Refused{Fields: fields}
}

// slowStep finds the slow step a ticket answers, in a run that has not ended.
func (a Answering) slowStep(ref tickets.Ref) (*plan.Step, error) {
	run, _, err := a.Store.LoadRun(ref.RunID)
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
		if path == ref.Path && s.Slow {
			found = s
		}
	})
	if found == nil || stepplan.Final(run.Status) {
		return nil, tickets.ErrGone
	}
	return found, nil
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
	return a.Deliver(answer.RunID, Event(answer.Path, answer.Attempt), answer.Payload)
}

// Redeliver gives a run its kept ticket answers again. A step that waits for one takes it; one that took it already
// waits for nothing, so nothing changes.
func (a Answering) Redeliver(runID string) error {
	answers, err := a.Store.TicketAnswers(runID)
	if err != nil {
		return fmt.Errorf("reading the ticket answers of run %s: %w", runID, err)
	}
	found := []error{}
	for _, answer := range answers {
		found = append(found, a.deliver(answer))
	}
	return errors.Join(found...)
}

// Resume resumes each running run that no guard process drives, so a run whose process died goes on from its record
// once its lease lapsed, and gives each waiting run its kept ticket answers again. Each status is read a bounded batch
// at a time.
func (a Answering) Resume() error {
	running, err := a.Store.Runs(store.RunRunning)
	if err != nil {
		return fmt.Errorf("listing the running runs: %w", err)
	}
	for _, run := range running[:min(len(running), Batch)] {
		if a.Free(run.ID) {
			a.Drive(run.ID)
		}
	}
	waiting, err := a.Store.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range waiting[:min(len(waiting), Batch)] {
		found = append(found, a.Redeliver(run.ID))
	}
	return errors.Join(found...)
}
