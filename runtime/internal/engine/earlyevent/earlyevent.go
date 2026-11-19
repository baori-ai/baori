// Package earlyevent holds an outside event addressed to one run that came before the run's waitFor step parked, in
// the run database's ticket answers, so the step takes it once when it parks. A broadcast event is never held. A step
// holds at most Most distinct early events; a repeat of a held one is not counted, and the held rows of a run that
// ended are deleted in fixed batches.
package earlyevent

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// Prefix starts the ticket answer path of every held early event; no step path starts with it.
const Prefix = "~event/"

// Most is how many distinct early events one step holds at a time.
const Most = 8

// Batch is how many held rows of ended runs one age-out deletes at a time.
const Batch = 100

// The keys of a held row's payload: who sent the event and what it carried.
const (
	keySource  = "source"
	keyPayload = "payload"
)

// Path is the ticket answer path the early events of one event name are held under.
func Path(event string) string {
	return Prefix + event
}

// Event gives the event name a held row's path names, and whether the path is a held early event at all.
func Event(path string) (string, bool) {
	return strings.CutPrefix(path, Prefix)
}

// TicketPrefix starts the event of a slow tool's ticket answer, which the ticket answers keep already.
const TicketPrefix = "ticket:"

// Early is a delivery that found no step waiting for it: the run it is addressed to, none for a broadcast, and
// whether it is a held event given again.
type Early struct {
	RunID   string
	Event   string
	Source  string
	Payload any
	At      time.Time
	Again   bool
}

// Hold keeps an early event addressed to a run. A broadcast, a held event given again and a ticket answer are not
// held. A full step refuses it with store.ErrHeldFull, logged with the step, the sender and the reason, and the
// sender is told to retry later. It says whether this call held the event.
func Hold(s store.Claims, d Early) (bool, error) {
	if d.RunID == "" || d.Again || strings.HasPrefix(d.Event, TicketPrefix) {
		return false, nil
	}
	answer := store.TicketAnswer{
		RunID: d.RunID, Path: Path(d.Event), At: d.At, Payload: map[string]any{keySource: d.Source, keyPayload: d.Payload},
	}
	held, err := s.HoldAnswer(answer, Most)
	if errors.Is(err, store.ErrHeldFull) {
		slog.Warn("an early event was refused", "run", d.RunID, "step", answer.Path, "sender", d.Source,
			"reason", err.Error())
		return false, err
	}
	if err != nil {
		return false, fmt.Errorf("holding an early event of run %s: %w", d.RunID, err)
	}
	return held, nil
}

// Parts gives the sender and payload of a held row.
func Parts(answer store.TicketAnswer) (string, any) {
	held, _ := answer.Payload.(map[string]any)
	source, _ := held[keySource].(string)
	return source, held[keyPayload]
}

// Take finds the oldest held early event of a name not yet delivered whose sender a step accepts: any sender when the
// step names none. fits refuses a payload the step's schema does not take, which stays held and is never applied.
func Take(answers []store.TicketAnswer, event, from string, fits func(any) error) (store.TicketAnswer, bool) {
	for _, answer := range answers {
		if answer.Delivered || answer.Path != Path(event) {
			continue
		}
		source, payload := Parts(answer)
		if (from == "" || from == source) && fits(payload) == nil {
			return answer, true
		}
	}
	return store.TicketAnswer{}, false
}

// Forget deletes the held early events of runs that ended, a fixed batch at a time, until none is left.
func Forget(s store.Claims) error {
	for {
		gone, err := s.ForgetHeld(Prefix, Batch)
		if err != nil {
			return fmt.Errorf("forgetting the early events of ended runs: %w", err)
		}
		if gone < Batch {
			return nil
		}
	}
}
