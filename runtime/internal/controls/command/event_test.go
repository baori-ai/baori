package command_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/controls/capacity"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

var errDown = errors.New("the store is down")

// downStore is a store whose control state, or whose runs, cannot be read.
type downStore struct {
	*memory.Store
	state, list, load bool
}

func (d downStore) Control() (store.ControlState, error) {
	if d.state {
		return store.ControlState{}, errDown
	}
	return d.Store.Control()
}

func (d downStore) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	if d.list {
		return nil, 0, errDown
	}
	return d.Store.LapsedRuns(status, now, after, limit)
}

func (d downStore) LoadRun(id string) (store.Run, []store.StepResult, error) {
	if d.load {
		return store.Run{}, nil, errDown
	}
	return d.Store.LoadRun(id)
}

func eventOn(t *testing.T, held downStore, control, signer string) (gateevent.Answer, error) {
	t.Helper()
	service, err := controls.New(held, fixedClock{})
	if err != nil {
		t.Fatal(err)
	}
	return command.Event(service, held, gateevent.New(control, signer, "P-1", fixedClock{}.Now()))
}

func seeded(t *testing.T, runs int) *memory.Store {
	t.Helper()
	held := memory.New()
	for n := range runs {
		run := store.Run{ID: "run_" + strconv.Itoa(n), Status: store.RunRunning, Created: fixedClock{}.Now()}
		if err := held.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return held
}

// @obligation AC-85
func TestAC85ASecondRaiseRecordsNoSecondStopAndTheRecordNamesWhoAsked(t *testing.T) {
	held := downStore{Store: seeded(t, 250)}
	for _, c := range []struct {
		control, signer, inForce string
		already                  bool
		running                  int
	}{
		{gateevent.RaiseStop, gateevent.SignerEgret, store.ControlEmergencyStop, false, 250},
		{gateevent.RaiseStop, gateevent.SignerPerson, store.ControlEmergencyStop, true, 250},
		{gateevent.ReleaseStop, gateevent.SignerPerson, store.ControlNone, false, 0},
		{gateevent.ReleaseStop, gateevent.SignerPerson, store.ControlNone, true, 0},
	} {
		got, err := eventOn(t, held, c.control, c.signer)
		want := gateevent.Answer{Control: c.control, InForce: c.inForce, Already: c.already, Running: c.running}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("AC-85 %s by %s answered %+v, %v, want %+v", c.control, c.signer, got, err, want)
		}
	}
	records, err := held.ControlRecords(10)
	if err != nil || len(records) != 2 {
		t.Fatalf("AC-85 the record of controls holds %+v, %v, want one stop and one undo", records, err)
	}
	if records[1].Who != "Egret, through the location gate" || records[0].Who != "P-1 through the location gate" {
		t.Fatalf("AC-85 the record of controls names %q and %q", records[1].Who, records[0].Who)
	}
}

func TestAnEventOnAStoreThatIsDownIsAnError(t *testing.T) {
	for name, c := range map[string]struct {
		held    downStore
		control string
	}{
		"state":           {downStore{state: true}, gateevent.WakeDatabase},
		"running count":   {downStore{list: true}, gateevent.RaiseStop},
		"pins":            {downStore{list: true}, gateevent.ReadPins},
		"the oldest runs": {downStore{load: true}, gateevent.ReadPins},
	} {
		c.held.Store = seeded(t, 1)
		if _, err := eventOn(t, c.held, c.control, gateevent.SignerPerson); !errors.Is(err, errDown) {
			t.Errorf("%s: got %v, want the store's error", name, err)
		}
	}
}

func TestAnEmptyStoreHasNoWaitingRuns(t *testing.T) {
	got, err := eventOn(t, downStore{Store: memory.New()}, gateevent.ReadPins, gateevent.SignerEgret)
	if want := `{"contract_version":"1","releases":[],"more":false}`; err != nil || string(got.Pins) != want {
		t.Fatalf("got %s, %v, want %s", got.Pins, err, want)
	}
}

// note is a cap whose moves can fail.
type note struct {
	state   string
	earlier int
	stays   bool
}

func (n *note) Lower(earlier *int, _, done bool) error {
	if n.earlier = *earlier; n.stays && !done {
		return errDown
	}
	n.state = capacity.Lowered
	return nil
}

func (n *note) Restore(*int) error {
	if n.stays {
		return errDown
	}
	return nil
}
func (n *note) Forget() error { return nil }
func (n *note) Settle() error { return nil }
func (n *note) State() string { return n.state }
func (n *note) Earlier() *int {
	if n.earlier == 0 {
		return nil
	}
	return &n.earlier
}

func TestTheAnswerSaysHowTheCapStandsAndWhatItWas(t *testing.T) {
	held, lanes := memory.New(), &note{stays: true}
	service, err := controls.New(held, fixedClock{})
	if err != nil {
		t.Fatal(err)
	}
	service.Cap(lanes)
	earlier := 40
	for _, c := range []struct {
		control, capacity, inForce string
		capped, stays              bool
	}{
		{gateevent.ReleaseStop, gateevent.CapacityFailed, store.ControlNone, false, true},
		{gateevent.RaiseStop, gateevent.CapacityFailed, store.ControlEmergencyStop, false, true},
		{gateevent.RaiseStop, gateevent.CapacityLowered, store.ControlEmergencyStop, true, true},
		{gateevent.ReleaseStop, gateevent.CapacityFailed, store.ControlEmergencyStop, false, true},
		{gateevent.ReleaseStop, gateevent.CapacityRestored, store.ControlNone, false, false},
	} {
		lanes.stays = c.stays
		event := gateevent.New(c.control, gateevent.SignerPerson, "sara", fixedClock{}.Now())
		event.Earlier, event.Capped = &earlier, c.capped
		got, err := command.Event(service, held, event)
		if err != nil || got.Capacity != c.capacity || got.InForce != c.inForce || got.Earlier == nil || *got.Earlier != 40 {
			t.Errorf("%s answered %+v %v, want the capacity %s under %s", c.control, got, err, c.capacity, c.inForce)
		}
	}
}
