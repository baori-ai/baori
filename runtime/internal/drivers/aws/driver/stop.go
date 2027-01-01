package driver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/pins"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// stopNote starts the description of the live alias while the driver itself has lowered the cap: the cap before it,
// -1 for none, follows. It is the only place that outlives the gate when the run database could not be written.
const stopNote = "Baori emergency stop: capacity before it "

// errNoHalf marks a stop of which neither half was done.
var errNoHalf = errors.New("neither half of the emergency stop was done")

// stopping is one stop or release on one function: its names, its Lambda client and who asked.
type stopping struct {
	name  string
	on    lambda.Client
	asked drivers.Asked
}

func (d *Driver) stopping(environment drivers.EnvironmentRef, asked drivers.Asked) (stopping, error) {
	n, err := namesOf(environment)
	if err != nil {
		return stopping{}, err
	}
	return stopping{name: n.function(), on: lambda.Client{Call: d.guarded(n)}, asked: asked}, nil
}

// send invokes the function with one control event and reads what its guard did.
func (s stopping) send(ctx context.Context, control string, earlier *int, capped bool) (gateevent.Answer, error) {
	event := s.event(control)
	event.Earlier, event.Capped = earlier, capped
	return s.tell(ctx, event)
}

func (s stopping) event(control string) gateevent.Event {
	event := gateevent.New(control, s.asked.Kind, cmp.Or(s.asked.Person, s.asked.Key, s.asked.Kind), s.asked.At)
	if control == gateevent.ReleaseStop {
		event.Issued = s.asked.Issued.UTC().Format(time.RFC3339)
	}
	return event
}

func (s stopping) tell(ctx context.Context, event gateevent.Event) (gateevent.Answer, error) {
	raw, err := s.on.Invoke(ctx, s.name, event)
	if err != nil {
		return gateevent.Answer{}, err
	}
	var answer gateevent.Answer
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Control != event.Control {
		return gateevent.Answer{}, fmt.Errorf("the function %s gave no answer to %s", s.name, event.Control)
	}
	return answer, nil
}

// ReadPins asks the environment's own guard what its runs that are not finished need. An environment with no live
// version has no such run.
func (d *Driver) ReadPins(ctx context.Context, environment drivers.EnvironmentRef) (contract.PinnedRuns, error) {
	return d.cfg.Pinned(ctx, environment)
}

func (d *Driver) askPins(ctx context.Context, environment drivers.EnvironmentRef) (contract.PinnedRuns, error) {
	s, err := d.stopping(environment, drivers.Asked{Kind: gateevent.SignerEgret, At: d.now()})
	if err != nil {
		return contract.PinnedRuns{}, err
	}
	live, err := s.on.Pointed(ctx, s.name)
	if err != nil {
		return contract.PinnedRuns{}, err
	}
	if live == "" {
		return pins.None(), nil
	}
	s.on.Call.Retry.Attempts = 1
	answer, err := s.send(ctx, gateevent.ReadPins, nil, false)
	if err != nil {
		return contract.PinnedRuns{}, err
	}
	return pins.Read(answer.Pins)
}

// noted is the cap the driver noted before it lowered it itself, nil when it did not.
func (s stopping) noted(ctx context.Context) *int {
	words, err := s.on.Described(ctx, s.name)
	if err != nil {
		return nil
	}
	return readNote(words)
}

func readNote(words string) *int {
	after, found := strings.CutPrefix(words, stopNote)
	earlier, err := strconv.Atoi(after)
	if !found || err != nil {
		return nil
	}
	return &earlier
}

// earlier is the cap before the stop: the one noted at a first press that got only half way, else the one set now.
func (s stopping) earlier(ctx context.Context) *int {
	if noted := s.noted(ctx); noted != nil {
		return noted
	}
	lanes, err := s.on.LanesOf(ctx, s.name)
	if err != nil {
		return nil
	}
	return &lanes
}

// cut lowers the cap with the driver's own rights, after it noted the cap it replaces. A cap nobody could read is left
// alone, as no release could put it back.
func (s stopping) cut(ctx context.Context, earlier *int, running int) string {
	if earlier == nil || s.on.Describe(ctx, s.name, stopNote+strconv.Itoa(*earlier)) != nil ||
		s.on.Lanes(ctx, s.name, capacity.Target(*earlier, running)) != nil {
		return drivers.HalfFailed
	}
	return drivers.CapacityLowered
}

// restore puts the cap back with the driver's own rights.
func (s stopping) restore(ctx context.Context, earlier *int) error {
	if earlier == nil {
		return nil
	}
	if *earlier == capacity.Uncapped {
		return s.on.ClearLanes(ctx, s.name)
	}
	return s.on.Lanes(ctx, s.name, *earlier)
}

// forget drops the driver's own note once the guard keeps the earlier cap, or the cap is back.
func (s stopping) forget(ctx context.Context) {
	if s.noted(ctx) != nil {
		_ = s.on.Describe(ctx, s.name, "")
	}
}

// RaiseStop raises the flag in the run database through the environment's own guard, which then lowers the cap to what
// the console and the runs still running need. A cap the guard could not lower is lowered with the driver's own
// rights, and so is one whose flag failed, which is then not called stopped. A second press finishes what the first
// left and records no second stop.
func (d *Driver) RaiseStop(
	ctx context.Context, environment drivers.EnvironmentRef, asked drivers.Asked,
) (drivers.StopHalves, error) {
	s, err := d.stopping(environment, asked)
	if err != nil {
		return drivers.StopHalves{}, err
	}
	earlier := s.earlier(ctx)
	answer, err := s.send(ctx, gateevent.RaiseStop, earlier, false)
	if err != nil || answer.InForce != store.ControlEmergencyStop {
		halves := drivers.StopHalves{Flag: drivers.HalfFailed, Capacity: s.cut(ctx, earlier, 0)}
		if halves.Capacity == drivers.HalfFailed {
			return halves, errors.Join(errNoHalf, err)
		}
		return halves, nil
	}
	halves := drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.CapacityLowered, Already: answer.Already}
	if answer.Capacity == gateevent.CapacityLowered {
		s.forget(ctx)
		return halves, nil
	}
	halves.Capacity = s.lower(ctx, earlier, answer)
	return halves, nil
}

// lower lowers the cap the guard could not, and tells the guard, which then keeps the earlier cap in place of the
// driver's own note.
func (s stopping) lower(ctx context.Context, earlier *int, answer gateevent.Answer) string {
	if answer.Earlier != nil {
		earlier = answer.Earlier
	}
	done := s.cut(ctx, earlier, answer.Running)
	if done == drivers.HalfFailed || answer.Capacity == "" {
		return done
	}
	if kept, err := s.send(ctx, gateevent.RaiseStop, earlier, true); err == nil && kept.Earlier != nil {
		s.forget(ctx)
	}
	return done
}

// ReleaseStop puts the cap back and then clears the flag, through the environment's own guard. A cap the guard could
// not put back is put back with the driver's own rights; when that fails too the stop stays in force, and the answer
// names the half that failed. A release signed before the stop in force began is ErrOldRelease and moves nothing.
func (d *Driver) ReleaseStop(
	ctx context.Context, environment drivers.EnvironmentRef, asked drivers.Asked,
) (drivers.StopHalves, error) {
	s, err := d.stopping(environment, asked)
	if err != nil {
		return drivers.StopHalves{}, err
	}
	noted := s.noted(ctx)
	answer, err := s.send(ctx, gateevent.ReleaseStop, noted, false)
	if err != nil {
		return drivers.StopHalves{}, err
	}
	if answer.Old {
		return drivers.StopHalves{}, drivers.ErrOldRelease
	}
	halves := drivers.StopHalves{Flag: flagOf(answer), Capacity: drivers.CapacityRestored, Already: answer.Already}
	if answer.Capacity != gateevent.CapacityRestored {
		halves = s.finish(ctx, noted, answer)
	}
	if halves.Whole() {
		s.forget(ctx)
	}
	return halves, nil
}

// finish does the half of a release the guard could not: it puts the cap back with the driver's own rights, and has
// the guard clear a flag that is still raised.
func (s stopping) finish(ctx context.Context, earlier *int, answer gateevent.Answer) drivers.StopHalves {
	if answer.Earlier != nil {
		earlier = answer.Earlier
	}
	halves := drivers.StopHalves{Flag: flagOf(answer), Capacity: drivers.CapacityRestored, Already: answer.Already}
	if s.restore(ctx, earlier) != nil {
		halves.Capacity = drivers.HalfFailed
		return halves
	}
	if halves.Flag == drivers.FlagCleared {
		return halves
	}
	cleared, err := s.send(ctx, gateevent.ReleaseStop, earlier, true)
	if halves.Flag = flagOf(cleared); err != nil || halves.Flag == drivers.FlagRaised {
		halves.Flag = drivers.HalfFailed
	}
	return halves
}

func flagOf(answer gateevent.Answer) string {
	if answer.InForce == store.ControlEmergencyStop {
		return drivers.FlagRaised
	}
	return drivers.FlagCleared
}
