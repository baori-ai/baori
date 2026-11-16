package door

import (
	"errors"
	"net/http"
)

// ErrEventRefused marks an event whose run the agent's input refused, so it starts nothing and is logged.
var ErrEventRefused = errors.New("the agent's input refuses this event")

// Resend is the 503 sentence for a delivery some of whose runs could not be started or recorded.
const Resend = "Not every event of this delivery could start its run, so send the delivery again. " +
	"The events that already started answer with their runs and start nothing new."

// Started is what the runs of one delivery came to: their run ids in order, whether every one was started by an
// earlier delivery, whether one could not be started for a passing reason, the events that start none, and the
// runs whose repeat record was not kept.
type Started struct {
	RunIDs   []string
	Replayed bool
	Retry    bool
	Skipped  []Skipped
	Unkept   []string
}

// StartAll starts each planned run once by its own repeat key. A run that cannot start for a passing reason is let
// go, so a resent delivery starts it, while the others go on.
func (r *Repeats) StartAll(runs []Planned, start func(Planned) (string, error)) Started {
	got := Started{RunIDs: []string{}, Replayed: len(runs) > 0}
	for _, run := range runs {
		answer, err := r.Once(run.Repeat, func() (string, error) { return start(run) })
		got.take(run, answer, err)
	}
	return got
}

func (s *Started) take(run Planned, answer Answer, err error) {
	if answer.RunID != "" {
		s.RunIDs = append(s.RunIDs, answer.RunID)
		s.Replayed = s.Replayed && answer.Replayed
		if err != nil {
			s.Unkept = append(s.Unkept, answer.RunID)
		}
		return
	}
	s.Replayed = false
	switch {
	case errors.Is(err, ErrEventRefused):
		s.Skipped = append(s.Skipped, Skipped{Type: run.Type, ID: run.ID, Why: SkippedRefused})
	case errors.Is(err, ErrOtherBody):
		s.Skipped = append(s.Skipped, Skipped{Type: run.Type, ID: run.ID, Why: SkippedOtherBody})
	default:
		s.Retry = true
	}
}

// Status is the answer a delivery's runs give: 503 to have it resent, 202 when a run started or was replayed, and
// 200 when none did.
func (s Started) Status() int {
	switch {
	case s.Retry:
		return http.StatusServiceUnavailable
	case len(s.RunIDs) == 0:
		return http.StatusOK
	default:
		return http.StatusAccepted
	}
}
