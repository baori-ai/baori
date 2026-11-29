package waitdue

import (
	"errors"

	"github.com/baori-ai/baori/runtime/internal/engine/earlyevent"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// NotAwaited is a delivery no step of the run waits for: refused when it came after its waitFor step ended, and
// otherwise held early.
func (d Deadlines[R]) NotAwaited(seen R, delivery earlyevent.Delivery) error {
	if err := Late(seen, delivery); err != nil {
		return err
	}
	return d.holdEarly(seen.Record().ID, delivery)
}

// LateForEnded refuses a targeted event addressed to a run that already ended, when the waitFor steps it was for
// ended by their deadline or by another arrival. A run still going is left to the delivery itself.
func (d Deadlines[R]) LateForEnded(delivery earlyevent.Delivery) error {
	if delivery.RunID == "" || delivery.Took != nil {
		return nil
	}
	r, err := d.Open(delivery.RunID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !stepplan.Final(r.Record().Status) {
		return nil
	}
	return Late(r, delivery)
}

// holdEarly keeps an event no step waits for yet, and gives it at once to a step that parked for it as it was held.
func (d Deadlines[R]) holdEarly(runID string, delivery earlyevent.Delivery) error {
	early := earlyevent.Early{
		RunID: delivery.RunID, Event: delivery.Event, Source: delivery.Source, Payload: delivery.Payload,
		At: d.Clock.Now(), Again: delivery.Took != nil,
	}
	if held, err := earlyevent.Hold(d.Store, early); !held || !d.parkedFor(runID, delivery) {
		return err
	}
	d.After(runID, func(bool) {
		d.Failed(runID, "a held early event could not be given to its run", d.giveHeld(early))
	})
	return nil
}

// parkedFor reads the run again, after an early event was held, and says whether a step parked for it meanwhile.
func (d Deadlines[R]) parkedFor(runID string, delivery earlyevent.Delivery) bool {
	now, err := d.Open(runID)
	return err == nil && len(earlyevent.Awaiting(byPath(now.Saved()), delivery.Event)) > 0
}

// giveHeld gives an early event just held to the step that parked as it was held, under the run's lock, so it never
// waits for the next start or wake; the drive then goes on.
func (d Deadlines[R]) giveHeld(early earlyevent.Early) error {
	return earlyevent.GiveHeld(d.Store, early, func(took *store.Took, payload any) error {
		given := earlyevent.Delivery{
			Event: early.Event, Source: early.Source, RunID: early.RunID, Payload: payload, Took: took,
		}
		taken, err := d.Deliver(early.RunID, given)
		if taken && err == nil {
			d.Resume(early.RunID)
		}
		return err
	})
}
