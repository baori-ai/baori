package earlyevent

import (
	"fmt"
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Delivery is an outside event. An empty RunID offers it to every run waiting for that event.
type Delivery struct {
	Event   string
	Source  string
	RunID   string
	Payload any
	// Took names the held early event this delivery gives again; it is never held a second time.
	Took *store.Took
}

// Delivered is what one delivery did: how many runs took the event, and how many have it queued behind the run's
// drive, to take it once the drive lets the run go if a step still waits for it then.
type Delivered struct {
	Taken  int `json:"delivered"`
	Queued int `json:"queued"`
}

// Again is a held early event given to its run once more, naming the held row it gives.
func Again(held store.TicketAnswer) Delivery {
	event, _ := Event(held.Path)
	source, payload := Parts(held)
	took := &store.Took{Path: held.Path, Attempt: held.Attempt}
	return Delivery{Event: event, Source: source, RunID: held.RunID, Payload: payload, Took: took}
}

// Taken reads a run's held early events as its waitFor step parks and gives the step's result when it takes one:
// done, with the payload and the held row it took. fits refuses a payload the step's schema does not take.
func Taken(s store.Claims, runID, event, from string, fits func(any) error) (store.StepResult, bool, error) {
	answers, err := s.TicketAnswers(runID)
	if err != nil {
		return store.StepResult{}, false, err
	}
	held, found := Take(answers, event, from, fits)
	if !found {
		return store.StepResult{}, false, nil
	}
	_, payload := Parts(held)
	took := &store.Took{Path: held.Path, Attempt: held.Attempt}
	return store.StepResult{Status: events.StatusDone, Attempt: 1, Output: payload, Took: took}, true, nil
}

// GiveHeld gives an event just held to a step that parked as it was held, so it never waits for the next start or
// wake: under the run's lock it reads the run's held events and gives the oldest of the event's name and sender not
// yet delivered, naming the row it took. give leaves an event no step waits for, or whose payload it refuses, held.
func GiveHeld(s store.Claims, d Early, give func(took *store.Took, payload any) error) error {
	answers, err := s.TicketAnswers(d.RunID)
	if err != nil {
		return err
	}
	held, found := Take(answers, d.Event, d.Source, func(any) error { return nil })
	if !found {
		return nil
	}
	_, payload := Parts(held)
	return give(&store.Took{Path: held.Path, Attempt: held.Attempt}, payload)
}

// Awaiting gives the paths of the saved steps that wait for an event, in path order.
func Awaiting(saved map[string]store.StepResult, event string) []string {
	found := []string{}
	for _, path := range slices.Sorted(maps.Keys(saved)) {
		if res := saved[path]; res.Status == events.StatusWaiting && res.Awaiting == event {
			found = append(found, path)
		}
	}
	return found
}

// Offer gives an event to every run that runs or waits, or to the one it names, and says whether it reached a run.
func Offer(s interface {
	Runs(status string) ([]store.Run, error)
}, d Delivery, give func(runID string) error,
) (bool, error) {
	reached := false
	for _, status := range []string{store.RunRunning, store.RunWaiting} {
		runs, err := s.Runs(status)
		if err != nil {
			return reached, fmt.Errorf("listing %s runs: %w", status, err)
		}
		for _, run := range runs {
			if d.RunID != "" && d.RunID != run.ID {
				continue
			}
			reached = true
			if err := give(run.ID); err != nil {
				return reached, err
			}
		}
	}
	return reached, nil
}
