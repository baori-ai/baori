package pinwire_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/controls/command"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	first  = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	second = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

type nobody struct{}

func (nobody) Act(string, seams.Verdict) (bool, error) { return true, nil }

func opened(t *testing.T) *embedded.Store {
	t.Helper()
	held, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	for id, digest := range map[string]string{"a": first, "b": second} {
		run := store.Run{ID: id, Agent: "refund", Status: store.RunWaiting, Created: time.Unix(1000, 0)}
		run.ReleaseDigest = digest
		if err := held.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	return held
}

func asks(control, digest, choice string) gateevent.Event {
	event := gateevent.New(control, gateevent.SignerPerson, "sara", time.Unix(2000, 0))
	event.Release, event.Choice = digest, choice
	return event
}

func read(t *testing.T, held *embedded.Store) gateevent.Answer {
	t.Helper()
	raw, err := command.Pins(held)
	if err != nil {
		t.Fatal(err)
	}
	return gateevent.Answer{Control: gateevent.ReadPins, Pins: raw}
}

// @obligation AC-104
func TestAC104AReadOfThePinsMarksTheKeptReleaseAlone(t *testing.T) {
	held := opened(t)
	keep := asks(gateevent.ChoosePins, first, gateevent.Keep)
	if got, err := pinwire.Event(t.Context(), held, nobody{}, keep, gateevent.Answer{}); err != nil || got.Already {
		t.Fatalf("AC-104 the keep gave %+v, %v", got, err)
	}
	got, err := pinwire.Event(t.Context(), held, nobody{}, asks(gateevent.ReadPins, "", ""), read(t, held))
	var pins contract.PinnedRuns
	if err == nil {
		err = json.Unmarshal(got.Pins, &pins)
	}
	if err != nil || len(pins.Releases) != 2 {
		t.Fatalf("AC-104 the read gave %s, %v", got.Pins, err)
	}
	for _, one := range pins.Releases {
		if kept := one.Kept != nil && *one.Kept; kept != (string(one.ReleaseDigest) == first) {
			t.Errorf("AC-104 the release %s is kept: %v", one.ReleaseDigest, kept)
		}
	}
	if _, err := pinwire.Mark(t.Context(), held, gateevent.Answer{Pins: json.RawMessage(`{`)}); err == nil {
		t.Error("AC-104 pins that do not read were marked")
	}
}

// @obligation AC-106
func TestAC106APulledReleaseIsReadFromTheStoreAndNoneIsWithoutASQLOne(t *testing.T) {
	held := opened(t)
	pull, pulled := asks(gateevent.PullRelease, first, ""), pinwire.Pulled(held)
	for _, already := range []bool{false, true} {
		got, err := pinwire.Event(t.Context(), held, nobody{}, pull, gateevent.Answer{})
		if err != nil || got.Already != already || got.Control != gateevent.PullRelease {
			t.Fatalf("AC-106 the pull gave %+v, %v, want already %v", got, err, already)
		}
	}
	for digest, want := range map[string]bool{first: true, second: false} {
		if got, err := pulled(t.Context(), digest); err != nil || got != want {
			t.Errorf("AC-106 %s is pulled: %v, %v, want %v", digest, got, err, want)
		}
	}
	if got, err := pinwire.Pulled(memory.New())(t.Context(), first); err != nil || got {
		t.Errorf("AC-106 a store in memory says %v, %v", got, err)
	}
}

func TestAnyOtherControlKeepsItsAnswerAndAClosedStoreMarksNothing(t *testing.T) {
	held := opened(t)
	given := gateevent.Answer{Control: gateevent.WakeDatabase, Already: true}
	got, err := pinwire.Event(t.Context(), held, nobody{}, asks(gateevent.WakeDatabase, "", ""), given)
	if err != nil || !got.Already || got.Control != given.Control {
		t.Errorf("another control gave %+v, %v", got, err)
	}
	pins := read(t, held)
	_ = held.Close()
	if _, err := pinwire.Mark(t.Context(), held, pins); err == nil {
		t.Error("a closed store marked the pins")
	}
}

// steps records what a cancel does to each run by its status, as the engine rules it.
type steps struct {
	runs  store.Store
	taken map[string]string
}

func (s steps) Act(runID string, verdict seams.Verdict) (bool, error) {
	run, _, err := s.runs.LoadRun(runID)
	s.taken[run.Status] = control.Step(run.Status, verdict)
	return err == nil, err
}

// AC-8: the cancel of a release ends its queued, waiting and parked runs, though none was ever held.
func TestAC8ACancelOfAReleaseReachesRunsThatWereNeverHeld(t *testing.T) {
	held := opened(t)
	for _, status := range []string{store.RunQueued, store.RunParked} {
		run := store.Run{ID: status, Agent: "refund", Status: status, Created: time.Unix(1000, 0), ReleaseDigest: first}
		if err := held.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
	ends := steps{runs: held, taken: map[string]string{}}
	event := asks(gateevent.ChoosePins, first, gateevent.Cancel)
	if _, err := pinwire.Event(t.Context(), held, ends, event, gateevent.Answer{}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{store.RunQueued, store.RunWaiting, store.RunParked} {
		if ends.taken[status] != control.StepEnd {
			t.Errorf("AC-8 a %s run took the step %q, want it ended", status, ends.taken[status])
		}
	}
}
