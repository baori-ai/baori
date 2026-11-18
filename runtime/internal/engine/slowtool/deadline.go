package slowtool

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// CodeExpired starts the error of a slow step whose ticket deadline passed with no answer kept.
const CodeExpired = "ticket_expired"

const (
	eventPrefix   = "ticket:"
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

// Passed tells whether a waiting run's earliest ticket deadline is set and has passed.
func Passed(run store.Run, now time.Time) bool {
	return !run.Deadline.IsZero() && !now.Before(run.Deadline)
}

// Due lists the steps that wait on a ticket whose deadline has passed and of whose attempt no answer is kept: a kept
// answer wins over the deadline, as the first answer always does.
func Due(saved []store.StepResult, answers []store.TicketAnswer, now time.Time) []store.StepResult {
	due := []store.StepResult{}
	for _, res := range saved {
		deadline, ok := DeadlineOf(res)
		if !ok || now.Before(deadline) {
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
	expired.Error = CodeExpired + ": no answer within " + within + ", by " + deadline.UTC().Format(time.RFC3339)
	return expired
}

// TicketWakes gives a one-time sweep wake at the deadline of each step of a run that waits on a ticket.
func TicketWakes(runID string, saved []store.StepResult) []wakes.Wake {
	found := []wakes.Wake{}
	for _, res := range saved {
		if deadline, ok := DeadlineOf(res); ok {
			found = append(found, wakes.ForTicket(runID, res.Path, attemptOf(res), deadline))
		}
	}
	return found
}
