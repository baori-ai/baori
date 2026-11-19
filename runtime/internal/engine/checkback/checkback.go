// Package checkback is the check-back reminder of a wait with no webhook: a slow tool that declares checkBack keeps
// the time of its next check in its parked marker, a one-time sweep wake fires then, and the sweep asks the tool's
// check whether the outside job finished. A finished job is given as the ticket's answer, through the same first
// answer wins path as a ticket, so a ticket and a check-back never apply twice; a job not ready arms exactly one next
// reminder at the declared interval, never at or past the ticket's deadline, which the deadline wake still ends.
package checkback

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Least is the shortest interval a check-back may declare (Q-B9-b).
const Least = time.Minute

const (
	keyCheckAt  = "checkAt"
	keyDeadline = "deadline"
	keyEvery    = "checkEvery"
	keyAgent    = "agent"
	keyWorker   = "worker"
)

// Owner is the run a reminder asks for: its agent and the generation of the worker it started on.
type Owner struct {
	Agent  string
	Worker int
}

// Checker is the worker's check call; a worker without one runs no check-back.
type Checker interface {
	Check(ctx context.Context, req wire.CheckRequest) (wire.CheckResponse, error)
}

// Next gives the next reminder after now at the interval, and false when it would fall at or after the deadline.
func Next(now time.Time, every time.Duration, deadline time.Time) (time.Time, bool) {
	if every <= 0 {
		return time.Time{}, false
	}
	next := now.Add(every).UTC().Truncate(time.Second)
	return next, next.Before(deadline)
}

// Mark writes the time of the first reminder into a slow step's parked marker, with the agent and the interval a
// reminder read by its key alone needs, when the step declares a check-back and a reminder falls before its deadline.
// Any other result stays as it was.
func Mark(res store.StepResult, owner Owner, every time.Duration, now time.Time) store.StepResult {
	deadline, waits := deadlineOf(res)
	next, fits := Next(now, every, deadline)
	if !waits || !fits {
		return res
	}
	marker := maps.Clone(res.Output.(map[string]any))
	marker[keyCheckAt] = next.Format(time.RFC3339)
	marker[keyEvery], marker[keyAgent], marker[keyWorker] = every.String(), owner.Agent, owner.Worker
	marked := res
	marked.Output = marker
	return marked
}

// At gives the time of a waiting step's next reminder; false when it has none.
func At(res store.StepResult) (time.Time, bool) {
	if res.Status != events.StatusWaiting {
		return time.Time{}, false
	}
	marker, _ := res.Output.(map[string]any)
	text, ok := marker[keyCheckAt].(string)
	at, err := time.Parse(time.RFC3339, text)
	return at, ok && err == nil
}

func deadlineOf(res store.StepResult) (time.Time, bool) {
	marker, ok := res.Output.(map[string]any)
	text, isText := marker[keyDeadline].(string)
	deadline, err := time.Parse(time.RFC3339, text)
	return deadline, ok && isText && err == nil && res.Status == events.StatusWaiting
}

// Earliest gives the earliest reminder of a run's steps, zero when none has one.
func Earliest(saved []store.StepResult) time.Time {
	earliest := time.Time{}
	for _, res := range saved {
		if at, ok := At(res); ok && (earliest.IsZero() || at.Before(earliest)) {
			earliest = at
		}
	}
	return earliest
}

// Sooner gives the sooner of a ticket deadline and a reminder time, either zero when there is none.
func Sooner(deadline, check time.Time) time.Time {
	if deadline.IsZero() || (!check.IsZero() && check.Before(deadline)) {
		return check
	}
	return deadline
}

// Wakes gives the one-time sweep wake of each step's next reminder, the lag after it the sweep waits.
func Wakes(runID string, saved []store.StepResult, lag time.Duration) []wakes.Wake {
	found := []wakes.Wake{}
	for _, res := range saved {
		if at, ok := At(res); ok {
			found = append(found, wakes.ForCheckBack(runID, res.Path, attemptOf(res), at.Add(lag)))
		}
	}
	return found
}

// Due lists the waiting steps whose reminder time has come, by path.
func Due(saved []store.StepResult, now time.Time) []store.StepResult {
	due := []store.StepResult{}
	for _, res := range saved {
		if at, ok := At(res); ok && !now.Before(at) {
			due = append(due, res)
		}
	}
	slices.SortFunc(due, func(a, b store.StepResult) int { return strings.Compare(a.Path, b.Path) })
	return due
}

// attemptOf reads the attempt a step's ticket answers from the event it waits on, ticket:<path>#<attempt>.
func attemptOf(res store.StepResult) int {
	_, number, _ := strings.Cut(res.Awaiting, "#")
	attempt := 0
	if _, err := fmt.Sscan(number, &attempt); err != nil {
		return res.Attempt
	}
	return attempt
}

// Reminder is one due reminder of a step: what the check is asked and where its ticket points.
type Reminder struct {
	Agent  string
	Result store.StepResult
	Input  any
	Every  time.Duration
}

// Checking runs due reminders: the worker's check, the first answer wins path a finished job takes, and the clock.
type Checking struct {
	Worker Checker
	Answer func(ref tickets.Ref, payload any) (bool, error)
	Now    func() time.Time
	// Mint gives the address of the step's ticket, the one its run call carried; nil gives none.
	Mint func(ref tickets.Ref) string
	// Own gives the check of a step that is not a slow tool's, such as a model callback fetched by its saved id, and
	// nil for a slow tool's step. Nil owns none.
	Own func(res store.StepResult) Checker
	// Callback takes what an owned check found, through the same first answer wins path as Answer.
	Callback func(ref tickets.Ref, payload any) (bool, error)
}

// ErrNoCheck says a step has no check to ask: its worker runs none and no other check owns it.
var ErrNoCheck = errors.New("the step has no check to ask")

// checkOf gives the check a step is asked through and the path its finding takes: its own, or the worker's.
func (c Checking) checkOf(res store.StepResult) (Checker, func(tickets.Ref, any) (bool, error)) {
	if c.Own != nil {
		if own := c.Own(res); own != nil {
			return own, c.Callback
		}
	}
	return c.Worker, c.Answer
}

// Fire asks the check once. A finished job is answered and the step keeps its result, which the answer then ends; a
// job not ready gives the step with exactly one next reminder, or none when the next would reach the deadline.
func (c Checking) Fire(ctx context.Context, due Reminder) (store.StepResult, error) {
	res := due.Result
	check, answer := c.checkOf(res)
	if check == nil {
		return res, ErrNoCheck
	}
	deadline, _ := deadlineOf(res)
	ref := tickets.Ref{RunID: runOf(res), Path: res.Path, Attempt: attemptOf(res), Deadline: deadline}
	ticket := &wire.Ticket{Deadline: deadline}
	if c.Mint != nil {
		ticket.URL = c.Mint(ref)
	}
	req := wire.CheckRequest{Agent: due.Agent, Path: res.Path, Input: due.Input, Ticket: ticket}
	found, err := check.Check(ctx, req)
	if err == nil && found.Ready {
		_, err = answer(ref, found.Output)
		if errors.Is(err, tickets.ErrAnswered) || errors.Is(err, tickets.ErrGone) {
			err = nil
		}
	}
	return Rearm(res, due.Every, c.Now()), err
}

// Cleared gives each step that has a reminder without it, so a run that ends asks no check again; a wake that still
// fires finds no reminder and does nothing.
func Cleared(saved []store.StepResult) []store.StepResult {
	cleared := []store.StepResult{}
	for _, res := range saved {
		if _, ok := At(res); ok {
			marker := maps.Clone(res.Output.(map[string]any))
			delete(marker, keyCheckAt)
			res.Output = marker
			cleared = append(cleared, res)
		}
	}
	return cleared
}

// Rearm gives a step its next reminder after now, or none when it would reach the deadline.
func Rearm(res store.StepResult, every time.Duration, now time.Time) store.StepResult {
	marker := maps.Clone(res.Output.(map[string]any))
	delete(marker, keyCheckAt)
	cleared := res
	cleared.Output = marker
	return Mark(cleared, ownerOf(res), every, now)
}

func ownerOf(res store.StepResult) Owner {
	marker, _ := res.Output.(map[string]any)
	agent, _ := marker[keyAgent].(string)
	return Owner{Agent: agent, Worker: generationOf(marker[keyWorker])}
}

// generationOf reads a worker generation kept in a marker, an int as written and a float64 once read back.
func generationOf(value any) int {
	switch number := value.(type) {
	case int:
		return number
	case float64:
		return int(number)
	}
	return 0
}

// EveryOf gives the interval a waiting step's reminders keep, zero when it has none.
func EveryOf(res store.StepResult) time.Duration {
	marker, _ := res.Output.(map[string]any)
	text, _ := marker[keyEvery].(string)
	every, _ := time.ParseDuration(text)
	return every
}

func runOf(res store.StepResult) string {
	marker, _ := res.Output.(map[string]any)
	runID, _ := marker["runId"].(string)
	return runID
}
