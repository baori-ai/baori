package command

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The names the record of controls gives to who asked through the location gate.
const (
	egretAsked  = "Egret, through the location gate"
	personAsked = " through the location gate"
)

// pageOfRuns bounds one page of the runs counted.
const pageOfRuns = 100

// Runs lists the runs of a store by status, oldest first, and reads one.
type Runs interface {
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
	LoadRun(runID string) (store.Run, []store.StepResult, error)
}

// Event does what one control event of the location gate asks, on the guard's own store. An emergency stop already in
// force stays as it is and no second one is recorded; a release with none in force changes nothing.
func Event(service *controls.Service, runs Runs, event gateevent.Event) (gateevent.Answer, error) {
	held, err := service.State()
	if err != nil {
		return gateevent.Answer{}, err
	}
	answer := gateevent.Answer{Control: event.Control, InForce: held.Action}
	switch event.Control {
	case gateevent.RaiseStop:
		return raise(service, runs, event, answer)
	case gateevent.ReleaseStop:
		return release(service, event, answer)
	case gateevent.ReadPins:
		answer.Pins, err = pins(runs)
	}
	return answer, err
}

func raise(service *controls.Service, runs Runs, event gateevent.Event, answer gateevent.Answer) (
	gateevent.Answer, error,
) {
	var err error
	if answer.Already = answer.InForce == store.ControlEmergencyStop; !answer.Already {
		if answer, err = applied(service, store.ControlEmergencyStop, event, answer); err != nil {
			return answer, err
		}
	}
	if held := service.Capacity(); held != nil {
		if answer.Already {
			_ = held.Lower(event.Earlier, false, event.Capped)
		}
		answer.Capacity, answer.Earlier = gateevent.CapacityFailed, held.Earlier()
		if held.State() == capacity.Lowered {
			answer.Capacity = gateevent.CapacityLowered
		}
	}
	answer.Running, err = Running(runs)
	return answer, err
}

// release puts the cap back and then clears the flag. With no stop in force the cap is put back all the same, as a
// raise whose flag failed lowered it. A cap that could not be put back is an answer, with the cap it should have.
func release(service *controls.Service, event gateevent.Event, answer gateevent.Answer) (gateevent.Answer, error) {
	held, err := service.Capacity(), error(nil)
	if held != nil {
		if answer.Earlier = held.Earlier(); answer.Earlier == nil {
			answer.Earlier = event.Earlier
		}
	}
	if answer.Already = answer.InForce != store.ControlEmergencyStop; answer.Already {
		if held != nil && !event.Capped {
			err = held.Restore(event.Earlier)
		}
	} else {
		answer, err = applied(service, store.ControlUndoEmergencyStop, event, answer)
	}
	var refused *controls.RefusedError
	switch {
	case held == nil:
		return answer, err
	case err == nil:
		answer.Capacity = gateevent.CapacityRestored
	case answer.Already, errors.As(err, &refused) && refused.Sentence == controls.NotRestored:
		answer.Capacity, err = gateevent.CapacityFailed, nil
	}
	return answer, err
}

// Running counts the runs still running, leased or not.
func Running(runs Runs) (int, error) {
	count, _, err := counted(runs, store.RunRunning)
	return count, err
}

// applied applies one control. One in force whose runs were not all brought in line yet counts as applied: the sweep
// finishes them.
func applied(service *controls.Service, action string, event gateevent.Event, answer gateevent.Answer) (
	gateevent.Answer, error,
) {
	who := egretAsked
	if event.Signer == gateevent.SignerPerson {
		who = event.Who + personAsked
	}
	held, err := service.Apply(controls.Request{
		Action: action, Who: who, Revision: -1, Earlier: event.Earlier, Capped: event.Capped,
	})
	if err != nil && !errors.Is(err, controls.ErrUnsettled) {
		return answer, err
	}
	answer.InForce = held.Action
	return answer, nil
}

// counted counts the runs of a status, leased or not, a page at a time, and gives the oldest.
func counted(runs Runs, status string) (int, string, error) {
	count, oldest, everyLease := 0, "", time.Unix(0, math.MaxInt64)
	for after := int64(0); ; {
		page, last, err := runs.LapsedRuns(status, everyLease, after, pageOfRuns)
		if err != nil {
			return 0, "", fmt.Errorf("counting the runs: %w", err)
		}
		if count == 0 && len(page) > 0 {
			oldest = page[0]
		}
		count += len(page)
		if len(page) < pageOfRuns {
			return count, oldest, nil
		}
		after = last
	}
}

// pinned is a document of pinned-runs.json.
type pinned struct {
	Version    string      `json:"contract_version"`
	Releases   []struct{}  `json:"releases"`
	More       bool        `json:"more"`
	Unrecorded *unfinished `json:"unrecorded,omitempty"`
}

type unfinished struct {
	Runs   int    `json:"runs"`
	Oldest string `json:"oldest_started_at"`
}

// pins says how many runs are not finished and when the oldest started. No run records its release yet, so all of them
// are under unrecorded.
func pins(runs Runs) (json.RawMessage, error) {
	found, first := pinned{Version: "1", Releases: []struct{}{}}, time.Time{}
	total := 0
	for _, status := range []string{
		store.RunRunning, store.RunWaiting, store.RunParked, store.RunQueued, store.RunHeld,
	} {
		count, oldest, err := counted(runs, status)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			continue
		}
		run, _, err := runs.LoadRun(oldest)
		if err != nil {
			return nil, fmt.Errorf("reading the oldest run: %w", err)
		}
		if total += count; first.IsZero() || run.Created.Before(first) {
			first = run.Created
		}
	}
	if total > 0 {
		found.Unrecorded = &unfinished{Runs: total, Oldest: first.UTC().Format(time.RFC3339)}
	}
	return json.Marshal(found)
}
