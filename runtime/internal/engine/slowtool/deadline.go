package slowtool

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// CodeExpired starts the error of a slow step whose ticket deadline passed with no answer kept.
const CodeExpired = "ticket_expired"

// Grace is how long after a ticket deadline the sweep waits before it fails the step. The ticket refuses an answer
// from its deadline on, but an answer it accepted just before may still be on its way to the store: the sweep leaves
// it that long to be kept, so an answer told 200 is never lost to the deadline.
const Grace = 10 * time.Second

const (
	eventPrefix   = earlyevent.TicketPrefix
	defaultWithin = "1h"
)

// DeadlineOf gives the deadline of a step that waits on its ticket, read from the parked marker it keeps; false when
// the step does not wait on a ticket or its marker names no deadline.
func DeadlineOf(res store.StepResult) (time.Time, bool) {
	if res.Status != events.StatusWaiting || !strings.HasPrefix(res.Awaiting, eventPrefix) {
		return time.Time{}, false
	}
	marker, isMap := res.Output.(map[string]any)
	text, isText := marker["deadline"].(string)
	if !isMap || !isText {
		return time.Time{}, false
	}
	deadline, err := time.Parse(time.RFC3339, text)
	return deadline, err == nil
}

// Shifted gives a step that waits on a ticket with its deadline moved on by a duration, and false for any other step.
func Shifted(res store.StepResult, by time.Duration) (store.StepResult, bool) {
	deadline, ok := DeadlineOf(res)
	if !ok {
		return res, false
	}
	marker := maps.Clone(res.Output.(map[string]any))
	marker["deadline"] = deadline.Add(by).UTC().Format(time.RFC3339)
	moved := res
	moved.Output = marker
	return moved, true
}

// Earliest gives the earliest deadline of the steps that wait on a ticket, zero when none does.
func Earliest(saved []store.StepResult) time.Time {
	earliest := time.Time{}
	for _, res := range saved {
		if deadline, ok := DeadlineOf(res); ok && (earliest.IsZero() || deadline.Before(earliest)) {
			earliest = deadline
		}
	}
	return earliest
}

// Passed tells whether a waiting run's earliest ticket deadline is set and has passed by the grace.
func Passed(run store.Run, now time.Time) bool {
	return !run.Deadline.IsZero() && !now.Before(run.Deadline.Add(Grace))
}

// Due lists the steps that wait on a ticket whose deadline has passed by the grace and of whose attempt no answer is
// kept: a kept answer wins over the deadline, as the first answer always does.
func Due(saved []store.StepResult, answers []store.TicketAnswer, now time.Time) []store.StepResult {
	due := []store.StepResult{}
	for _, res := range saved {
		deadline, ok := DeadlineOf(res)
		if !ok || now.Before(deadline.Add(Grace)) {
			continue
		}
		attempt := attemptOf(res)
		kept := slices.ContainsFunc(answers, func(answer store.TicketAnswer) bool {
			return answer.Path == res.Path && answer.Attempt == attempt
		})
		if !kept {
			due = append(due, res)
		}
	}
	slices.SortFunc(due, func(a, b store.StepResult) int { return strings.Compare(a.Path, b.Path) })
	return due
}

// attemptOf reads the attempt a waiting step's ticket answers from the event it waits on.
func attemptOf(res store.StepResult) int {
	_, number, found := strings.Cut(res.Awaiting, "#")
	attempt, err := strconv.Atoi(number)
	if !found || err != nil {
		return res.Attempt
	}
	return attempt
}

// Expire gives the result of a step whose ticket deadline passed with no answer: failed, marked expired, with an error
// that names the code, how long the ticket stayed open and when it closed, never the ticket address or token.
func Expire(step *plan.Step, res store.StepResult) store.StepResult {
	if step != nil && step.Kind == plan.KindWait {
		return waited(res)
	}
	deadline, _ := DeadlineOf(res)
	within := defaultWithin
	if step != nil && step.Deadline.Text != "" {
		within = step.Deadline.Text
	}
	expired := res
	expired.Status = events.StatusFailed
	expired.Attempt = attemptOf(res)
	expired.Awaiting = ""
	expired.Output = nil
	expired.Untrusted = false
	expired.Expired = true
	expired.Error = CodeExpired + ": no answer within " + within + expiredBy + deadline.UTC().Format(time.RFC3339)
	return expired
}

// expiredBy comes before the deadline in the error of an expired step.
const expiredBy = ", by "

// ExpiredBy gives the deadline an expired step's error names, as it is written there; empty for any other step.
func ExpiredBy(res store.StepResult) string {
	if !res.Expired {
		return ""
	}
	at := strings.LastIndex(res.Error, expiredBy)
	if at < 0 {
		return ""
	}
	return res.Error[at+len(expiredBy):]
}

// TicketWakes gives a one-time sweep wake, the grace after its deadline, for each step of a run that waits on a ticket.
func TicketWakes(runID string, saved []store.StepResult) []wakes.Wake {
	found := []wakes.Wake{}
	for _, res := range saved {
		if deadline, ok := DeadlineOf(res); ok {
			found = append(found, wakes.ForTicket(runID, res.Path, attemptOf(res), deadline.Add(Grace)))
		}
	}
	return found
}

// Sweeps tells whether an engine's sweep is its first, the one that also takes the waiting runs parked before runs
// kept a ticket deadline. A sweep that had to leave a busy run asks for the next one to be first again.
type Sweeps struct {
	mu    sync.Mutex
	swept bool
}

// First tells whether this sweep is the first, and marks it taken.
func (s *Sweeps) First() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	first := !s.swept
	s.swept = true
	return first
}

// Again makes the next sweep a first one again.
func (s *Sweeps) Again() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.swept = false
}

// SweepWaiting lists the waiting runs and gives each one parked at its budget to budget, and each one the sweep takes
// for its tickets (DueRun) to expire, joining what either could not do.
func SweepWaiting(s interface {
	Runs(string) ([]store.Run, error)
}, now time.Time, first bool,
	budget, expire func(runID string) error,
) error {
	runs, err := s.Runs(store.RunWaiting)
	if err != nil {
		return fmt.Errorf("listing the waiting runs: %w", err)
	}
	found := []error{}
	for _, run := range runs {
		if run.Reason == store.ReasonBudget {
			found = append(found, budget(run.ID))
		}
		if DueRun(run, now, first) {
			found = append(found, expire(run.ID))
		}
	}
	return errors.Join(found...)
}

// DueRun tells whether the sweep takes a waiting run for its tickets: its deadline passed, or, on the engine's first
// sweep, it has none written, as a run parked before runs kept one. A run parked at its budget is not taken.
func DueRun(run store.Run, now time.Time, first bool) bool {
	return run.Reason != store.ReasonBudget && (Passed(run, now) || first && run.Deadline.IsZero())
}

// Retries tells whether a slow step, or an AI step parked on a model callback, that failed as its ticket deadline
// passed has tries left for a new attempt, which mints a new ticket or starts a new call with a fresh deadline
// (D-01M7QMHPZGG0RRYBM7ZX4PZ9MH).
func Retries(step *plan.Step, saved store.StepResult, tries int) bool {
	return (step.Slow || step.Kind == plan.KindAI) && saved.Expired && saved.Status == events.StatusFailed &&
		saved.Attempt < tries
}

// RunCode is the run error code of a run that fails on a step whose ticket deadline passed, empty for any other, which
// the engine then ends with tool_failed. A group that fails on such a step carries its error, so the group fails the
// run with the same code.
func RunCode(res store.StepResult) string {
	if res.Expired || strings.HasPrefix(res.Error, CodeExpired+": no answer within ") {
		return CodeExpired
	}
	return ""
}
