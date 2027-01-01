package location

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// The two outcomes of an operation that went well: it changed or read something, or it was so before.
const (
	outcomeDone    = "done"
	outcomeAlready = "already"
)

// errTooLong is an operation that took more than its 60 seconds, and errBroke one whose driver broke down. Both are
// answered location-driver-failed.
var (
	errTooLong = errors.New("location: the operation took more than its time")
	errBroke   = errors.New("location: the driver broke down")
)

// did is what an operation did: whether it was so before, whether only part of it was done, and what it found.
type did struct {
	already bool
	partly  bool
	result  *contract.GateUploadOperationResult
}

// within runs an operation for at most OperationLimit, then gives up on it: its context ends, and the environment's
// lock is free for the next request.
func (h *operations) within(ctx context.Context, run func(context.Context) (did, error)) (did, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type ending struct {
		did did
		err error
	}
	ended := make(chan ending, 1)
	go func() {
		last := ending{err: errBroke}
		defer func() {
			_ = recover()
			ended <- last
		}()
		done, err := run(ctx)
		last = ending{did: done, err: err}
	}()
	select {
	case last := <-ended:
		return last.did, last.err
	case <-h.o.After(OperationLimit):
		return did{}, errTooLong
	}
}

// work is one operation as its handler gets it: the driver of the call, what was asked and when.
type work struct {
	driver drivers.Driver
	asked  *asked
	now    time.Time
	gate   *operations
}

// who is who asked, and when.
func (w work) who() drivers.Asked {
	return drivers.Asked{
		Kind: string(w.asked.who.kind), Key: w.asked.who.key, Person: w.asked.person(), At: w.now, Issued: w.asked.issued,
	}
}

// handlers is what does each operation of the closed list. A handler whose driver has no lever for it answers
// drivers.ErrNotSupported.
func handlers() map[string]func(context.Context, work) (did, error) {
	return map[string]func(context.Context, work) (did, error){
		OpSleepSet: setSleep, OpDatabaseWake: wakeDatabase, OpConsoleWake: wakeDatabase, OpPinnedRead: readPins,
		OpStopRaise: stop, OpStopRelease: stop, OpRunningRemove: remove, OpLifecycleSet: keepFolders,
		OpPinnedChoose: choosePins, OpAccessEnd: endAccess, OpAccessRestore: restoreAccess,
	}
}

// do runs one operation on the driver of the call. An operation nothing here or in the driver can do is refused as not
// supported, which the gate answers location-driver-failed.
func (h *operations) do(ctx context.Context, driver drivers.Driver, c *asked) (did, error) {
	run, ok := handlers()[c.operation]
	if !ok {
		return did{}, drivers.ErrNotSupported
	}
	return run(ctx, work{driver: driver, asked: c, now: h.o.Now(), gate: h})
}

// setSleep notes the setting before the cloud is asked for it, so one whose answer is lost is still handed back when
// Egret's access ends. One the cloud refused for a missing right was not made, and its note goes back.
func setSleep(ctx context.Context, w work) (did, error) {
	sleeper, ok := w.driver.(drivers.SleepSetter)
	values := w.asked.doc.Values
	if !ok || values == nil || values.Mode == nil {
		return did{}, drivers.ErrNotSupported
	}
	was := w.gate.sleepOf(w.asked)
	next := sleepChoice{Last: *values.Mode, Person: was.Person}
	if err := w.gate.noteSleep(w.asked, next); err != nil {
		return did{}, err
	}
	if err := sleeper.SetSleep(ctx, w.asked.attachment.Ref(), next.Last); err != nil {
		if missing := new(*drivers.MissingRightError); errors.As(err, missing) {
			err = errors.Join(err, w.gate.noteSleep(w.asked, was))
		}
		return did{}, err
	}
	if w.asked.who.kind != SignerPerson {
		return did{}, nil
	}
	next.Person = next.Last
	return did{}, w.gate.noteSleep(w.asked, next)
}

func wakeDatabase(ctx context.Context, w work) (did, error) {
	waker, ok := w.driver.(drivers.DatabaseWaker)
	if !ok {
		return did{}, drivers.ErrNotSupported
	}
	state, err := waker.WakeDatabase(ctx, w.asked.attachment.Ref())
	return did{
		already: state == drivers.DatabaseAwake, result: &contract.GateUploadOperationResult{Database: &state},
	}, err
}

// readPins gives what the runs that are not finished need, as the contract holds it: digests, counts and times. Any
// other field of the driver's answer does not reach the caller.
func readPins(ctx context.Context, w work) (did, error) {
	reader, ok := w.driver.(drivers.PinReader)
	if !ok {
		return did{}, drivers.ErrNotSupported
	}
	pins, err := reader.ReadPins(ctx, w.asked.attachment.Ref())
	if err != nil {
		return did{}, err
	}
	raw, err := json.Marshal(pins)
	if err != nil {
		return did{}, err
	}
	result := &contract.GateUploadOperationResult{}
	return did{result: result}, json.Unmarshal(raw, &result.PinnedRuns)
}

// stop raises or releases the emergency stop and names each half, and every location the environment is held by.
func stop(ctx context.Context, w work) (did, error) {
	stopper, ok := w.driver.(drivers.Stopper)
	if !ok {
		return did{}, drivers.ErrNotSupported
	}
	c := w.asked
	run := stopper.RaiseStop
	if c.operation == OpStopRelease {
		run = stopper.ReleaseStop
	}
	halves, err := run(ctx, c.attachment.Ref(), w.who())
	if err != nil {
		return did{}, err
	}
	return did{
		already: halves.Already, partly: !halves.Whole(),
		result: &contract.GateUploadOperationResult{
			EmergencyStop: &contract.GateUploadOperationResultEmergencyStop{
				Flag: halves.Flag, Capacity: halves.Capacity,
			},
			SharedLocations: c.locationsHeld(),
		},
	}, nil
}

// locationsHeld names every location that holds the environment when more than one does. One attached before its record
// kept a name is left out.
func (c *asked) locationsHeld() []contract.GateUploadLocation {
	names := []contract.GateUploadLocation{contract.GateUploadLocation(c.location)}
	for _, one := range c.sharing {
		if name := contract.GateUploadLocation(one.Location); one.Location != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 1 {
		return nil
	}
	slices.Sort(names)
	return names
}

// person is who the key belongs to, or empty when it names nobody.
func (c *asked) person() string {
	if len(c.who.by.Persons) == 0 {
		return ""
	}
	return c.who.by.Persons[0]
}

// answer is the body of an operation that went well.
func (c *asked) answer(done did) contract.GateUploadOperationAnswer {
	answer := contract.GateUploadOperationAnswer{
		Operation: c.operation, Location: contract.GateUploadLocation(c.location), Outcome: outcomeDone,
		RequestDigest: contract.Digest(c.digest), Result: done.result,
	}
	if c.environment != "" {
		environment := contract.GateUploadEnvironment(c.environment)
		answer.Environment = &environment
	}
	if done.already {
		answer.Outcome = outcomeAlready
	}
	return answer
}

// lacksSentence names the one right the location's role is not granted.
func lacksSentence(right string) string {
	return "The role of this location is not granted " + right + ", so nothing was changed. Grant it as " +
		"docs/drivers/aws.md says, then ask again. Deploy, wake and the emergency stop work without it."
}
