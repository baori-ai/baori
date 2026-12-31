package command

import (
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

// Runs lists the runs of a store by status, oldest first, and counts those not finished by release.
type Runs interface {
	LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error)
	PinnedRuns() (store.PinnedRuns, error)
}

// Event does what one control event of the location gate asks, on the guard's own store. An emergency stop already in
// force stays as it is and no second one is recorded; a release with none in force changes nothing, nor does one
// signed before the stop in force began, wherever that stop was raised.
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
		if answer.Old = signedBefore(event, held); answer.Old {
			return answer, nil
		}
		return release(service, event, answer)
	case gateevent.ReadPins:
		answer.Pins, err = Pins(runs)
	}
	return answer, err
}

// signedBefore says whether a release was signed before the stop in force began. A request is signed to the second, so
// one of the same second counts as after it. A release that does not say when it was signed counts as before it.
func signedBefore(event gateevent.Event, held store.ControlState) bool {
	if held.Action != store.ControlEmergencyStop {
		return false
	}
	issued, err := time.Parse(time.RFC3339, event.Issued)
	return err != nil || issued.Before(held.At.Truncate(time.Second))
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
	count, everyLease := 0, time.Unix(0, math.MaxInt64)
	for after := int64(0); ; {
		page, last, err := runs.LapsedRuns(store.RunRunning, everyLease, after, pageOfRuns)
		if err != nil {
			return 0, fmt.Errorf("counting the runs: %w", err)
		}
		count += len(page)
		if len(page) < pageOfRuns {
			return count, nil
		}
		after = last
	}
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
