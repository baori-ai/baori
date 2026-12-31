package location

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The folders of whether Egret may still ask, and of what a person or Egret last chose for each run database.
const (
	accessFolder = "gate-access"
	sleepFolder  = "gate-sleep"
	accessRecord = "egret"
)

// Whether Egret may ask. A record that is missing or does not read is never open.
const (
	accessOpen  = "open"
	accessEnded = "ended"
)

// How an environment was handed back, as the contract says it.
const (
	staysAwake     = "stays_awake"
	pausesWhenIdle = "pauses_when_idle"
)

// handedMost is how many environments one answer names.
const handedMost = 51

const handedNote = "The first call after a pause waits 16 to 33 seconds. Remove Egret's gate key from the settings " +
	"of this server too: take it out of BAORI_EGRET_GATE_KEYS and start the connector again."

// errNotKept is something the gate did and could not write down.
var errNotKept = errors.New("location: the gate could not keep what it did")

// access is whether Egret may ask, and, while an end is not finished, which idempotency key asked it and the steps
// done.
type access struct {
	State string   `json:"state"`
	Key   string   `json:"key,omitempty"`
	Steps []string `json:"steps,omitempty"`
}

// sleepChoice is what was last set for one run database, and what a person chose for it, empty for nothing.
type sleepChoice struct {
	Last   string `json:"last"`
	Person string `json:"person,omitempty"`
}

// ended refuses Egret once its access ended, or when nobody can read that it did not.
func (h *operations) ended(c *asked) string {
	if c.who.kind != SignerEgret {
		return ""
	}
	var held access
	found, err := h.records.read(accessFolder, accessRecord, &held)
	if err != nil || !found || held.State != accessOpen {
		return chain.CodeGateEgretAccessEnded
	}
	return ""
}

// sleepOf is what was set for a run database and what a person chose for it, empty when nothing is kept.
func (h *operations) sleepOf(c *asked) sleepChoice {
	var held sleepChoice
	if _, err := h.records.read(sleepFolder, c.lock(), &held); err != nil {
		return sleepChoice{}
	}
	return held
}

// noteSleep keeps what is set for a run database, and what a person chose for it.
func (h *operations) noteSleep(c *asked, held sleepChoice) error {
	if h.records.write(sleepFolder, c.lock(), held) != nil {
		return errNotKept
	}
	return nil
}

// restoreAccess lets Egret ask again.
func restoreAccess(_ context.Context, w work) (did, error) {
	var held access
	found, err := w.gate.records.read(accessFolder, accessRecord, &held)
	if err == nil && found && held.State == accessOpen {
		return did{already: true}, nil
	}
	return did{}, w.gate.keepAccess(access{State: accessOpen})
}

func (h *operations) keepAccess(held access) error {
	if h.records.write(accessFolder, accessRecord, held) != nil {
		return errNotKept
	}
	return nil
}

// handing is one end of Egret's access: every environment the gate holds, and how far it got.
type handing struct {
	w    work
	held access
}

// endAccess hands every environment of this gate back and then ends Egret's access. Each database is woken once, and
// rests as a person chose or pauses when idle. One that fails leaves the access open, and the same idempotency key goes
// on after the steps that are done. The mark waits for the operations of Egret's that still run.
func endAccess(ctx context.Context, w work) (did, error) {
	all, err := w.gate.o.Attached.All()
	if err != nil {
		return did{}, errNotKept
	}
	h := &handing{w: w}
	if _, err := w.gate.records.read(accessFolder, accessRecord, &h.held); err != nil {
		h.held = access{}
	}
	before := h.held.State == accessEnded
	if !before && h.held.Key != w.asked.key() {
		h.held.Key, h.held.Steps = w.asked.key(), nil
	}
	result, err := h.back(ctx, all, before)
	if err != nil || before {
		return did{already: before, result: result}, err
	}
	w.gate.access.Lock()
	defer w.gate.access.Unlock()
	if ctx.Err() != nil {
		return did{}, ctx.Err()
	}
	return did{result: result}, w.gate.keepAccess(access{State: accessEnded})
}

// back hands each environment back, unless that was done before, and says how each rests. Those at another location are
// counted in the note.
func (h *handing) back(
	ctx context.Context, all []Attachment, before bool,
) (*contract.GateUploadOperationResult, error) {
	left, others := []contract.GateUploadHandedBack{}, 0
	for _, one := range all {
		state, err := h.one(ctx, one, before)
		if err != nil {
			return nil, err
		}
		if one.Location != h.w.asked.location || one.Environment == "" || len(left) == handedMost {
			others++
			continue
		}
		left = append(left, contract.GateUploadHandedBack{
			Environment: contract.GateUploadEnvironment(one.Environment), State: state,
		})
	}
	note := handedNote
	if others > 0 {
		note += fmt.Sprintf(" Not listed here and handed back too: %d.", others)
	}
	return &contract.GateUploadOperationResult{Environments: left, Note: &note}, nil
}

// one wakes one environment and sets how its database rests, holding its lock, and gives how it rests. Nothing is set
// when nobody ever set it here: it pauses when idle since it was made. What was set last says whether there is
// anything to do, so a setting made after an end that stopped half way is put back too.
func (h *handing) one(ctx context.Context, held Attachment, before bool) (string, error) {
	gate, lock := h.w.gate, (&asked{environment: held.Environment, attachment: held}).lockOf()
	defer gate.locks.take(lock, false)()
	var chosen sleepChoice
	if _, err := gate.records.read(sleepFolder, lock, &chosen); err != nil {
		return "", errNotKept
	}
	rest, state := drivers.SleepPause, pausesWhenIdle
	if chosen.Person == drivers.SleepStayAwake {
		rest, state = drivers.SleepStayAwake, staysAwake
	}
	if before {
		return state, nil
	}
	driver, err := gate.o.driverFor(ctx, Place{Location: held.Location, Account: held.Account, Region: held.Region})
	if err != nil {
		return "", err
	}
	if waker, ok := driver.(drivers.DatabaseWaker); ok {
		if err := h.step("wake "+lock, func() error {
			_, err := waker.WakeDatabase(ctx, held.Ref())
			return err
		}); err != nil {
			return "", err
		}
	}
	if sleeper, ok := driver.(drivers.SleepSetter); ok && chosen.Last != "" && chosen.Last != rest {
		return state, h.rest(ctx, sleeper, held, sleepChoice{Last: rest, Person: chosen.Person})
	}
	return state, nil
}

// rest sets how a database rests and notes it, so the same end asked again does not set it twice.
func (h *handing) rest(ctx context.Context, sleeper drivers.SleepSetter, held Attachment, next sleepChoice) error {
	if err := sleeper.SetSleep(ctx, held.Ref(), next.Last); err != nil {
		return err
	}
	if h.w.gate.records.write(sleepFolder, (&asked{attachment: held}).lockOf(), next) != nil {
		return errNotKept
	}
	return nil
}

// step does one call to the cloud once for the idempotency key, and keeps that it was done.
func (h *handing) step(name string, call func() error) error {
	if slices.Contains(h.held.Steps, name) {
		return nil
	}
	if err := call(); err != nil {
		return err
	}
	h.held.Steps = append(h.held.Steps, name)
	return h.w.gate.keepAccess(h.held)
}
