package location

import (
	"context"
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

// do runs one operation on the driver of the call. An operation the driver has no lever for is refused as not
// supported, which the gate answers location-driver-failed.
func do(ctx context.Context, driver drivers.Driver, c *asked, now time.Time) (did, error) {
	ref := c.attachment.Ref()
	switch c.operation {
	case OpSleepSet:
		if sleeper, ok := driver.(drivers.SleepSetter); ok && c.doc.Values != nil && c.doc.Values.Mode != nil {
			return did{}, sleeper.SetSleep(ctx, ref, *c.doc.Values.Mode)
		}
	case OpDatabaseWake, OpConsoleWake:
		if waker, ok := driver.(drivers.DatabaseWaker); ok {
			state, err := waker.WakeDatabase(ctx, ref)
			return did{
				already: state == drivers.DatabaseAwake, result: &contract.GateUploadOperationResult{Database: &state},
			}, err
		}
	case OpStopRaise, OpStopRelease:
		if stopper, ok := driver.(drivers.Stopper); ok {
			return stop(ctx, stopper, c, now)
		}
	}
	return did{}, drivers.ErrNotSupported
}

// stop raises or releases the emergency stop and names each half, and every location the environment is held by.
func stop(ctx context.Context, stopper drivers.Stopper, c *asked, now time.Time) (did, error) {
	who := drivers.Asked{Kind: string(c.who.kind), Key: c.who.key, At: now}
	if len(c.who.by.Persons) > 0 {
		who.Person = c.who.by.Persons[0]
	}
	run := stopper.RaiseStop
	if c.operation == OpStopRelease {
		run = stopper.ReleaseStop
	}
	halves, err := run(ctx, c.attachment.Ref(), who)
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
