package pinning_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/controls/pinning"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/keeptable"
)

var errGone = errors.New("the database is gone")

func digestOf(n int) string { return fmt.Sprintf("sha256:%064x", n) }

// shelf keeps releases in memory, and fails each read or write once broken.
type shelf struct {
	held   []string
	needed []string
	who    string
	broken error
}

func (s *shelf) Load(context.Context) ([]string, error) { return s.held, s.broken }

func (s *shelf) Keep(_ context.Context, keep keeptable.Keep, needed []string) error {
	s.held, s.needed, s.who = append(s.held, keep.Digest), needed, keep.Who
	return nil
}

// ending is the engine as a cancel reaches it: it stops a run, unless the run finished meanwhile or it fails.
type ending struct {
	runs  store.Store
	to    string
	fails error
	who   string
	// heldOnly says the last verdict asked for held runs only.
	heldOnly bool
}

func (e *ending) Act(id string, verdict seams.Verdict) (bool, error) {
	if e.fails != nil {
		return false, e.fails
	}
	run, _, err := e.runs.LoadRun(id)
	if err != nil {
		return false, err
	}
	run.Status, e.who, e.heldOnly = e.to, verdict.Who, verdict.HeldOnly
	err = e.runs.UpdateRun(run)
	return err == nil, err
}

// unread is a run database that fails one kind of read.
type unread struct {
	store.Store
	pins, list, writes error
}

func (u unread) PinnedRuns() (store.PinnedRuns, error) {
	if u.pins != nil {
		return store.PinnedRuns{}, u.pins
	}
	return u.Store.PinnedRuns()
}

func (u unread) RunsOn(digest, after string, limit int) ([]string, error) {
	if u.list != nil {
		return nil, u.list
	}
	return u.Store.RunsOn(digest, after, limit)
}

func (u unread) Unresolved(id string) ([]store.Operation, error) {
	if u.writes != nil {
		return nil, u.writes
	}
	return u.Store.Unresolved(id)
}

func start(t *testing.T, runs store.Store, id, digest string) {
	t.Helper()
	run := store.Run{ID: id, Agent: "refund", Status: store.RunWaiting, Created: time.Unix(1000, 0)}
	run.ReleaseDigest = digest
	if err := runs.CreateRun(run); err != nil {
		t.Fatal(err)
	}
}

func asks(choice, digest string) gateevent.Event {
	event := gateevent.New(gateevent.ChoosePins, gateevent.SignerPerson, "sara", time.Unix(2000, 0))
	event.Release, event.Choice = digest, choice
	return event
}

// @obligation AC-104
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC104AKeepMakesRoomForFiveReleasesMoreAndRepeatsChangeNothing(t *testing.T) {
	runs, kept := memory.New(), &shelf{}
	for n := range 6 {
		start(t, runs, fmt.Sprintf("r%d", n), digestOf(n))
	}
	choice := pinning.Choice{Runs: runs, Kept: kept, Ends: &ending{runs: runs}}
	for n := range 5 {
		if got, err := choice.Do(t.Context(), asks(gateevent.Keep, digestOf(n))); err != nil || got.Already || got.Full {
			t.Fatalf("AC-104 keep %d gave %+v, %v", n, got, err)
		}
	}
	if len(kept.held) != 5 || len(kept.needed) != 6 || kept.who != "sara" {
		t.Fatalf("AC-104 the shelf holds %+v", kept)
	}
	if got, err := choice.Do(t.Context(), asks(gateevent.Keep, digestOf(5))); err != nil || !got.Full {
		t.Errorf("AC-104 a sixth keep gave %+v, %v", got, err)
	}
	for _, digest := range []string{digestOf(0), digestOf(99)} {
		if got, err := choice.Do(t.Context(), asks(gateevent.Keep, digest)); err != nil || !got.Already || got.Full {
			t.Errorf("AC-104 keeping %s again, or one no run waits on, gave %+v, %v", digest, got, err)
		}
	}
	kept.broken = errGone
	if _, err := choice.Do(t.Context(), asks(gateevent.Keep, digestOf(5))); !errors.Is(err, errGone) {
		t.Errorf("AC-104 a shelf that does not read gave %v", err)
	}
	choice.Runs = unread{Store: runs, pins: errGone}
	if _, err := choice.Do(t.Context(), asks(gateevent.Keep, digestOf(5))); !errors.Is(err, errGone) {
		t.Errorf("AC-104 runs that do not read gave %v", err)
	}
}

// @obligation AC-104
func TestAC104ACancelEndsTheWaitingRunsAndLeavesOneWithAWriteNobodyKnowsTheEndOf(t *testing.T) {
	runs := memory.New()
	for _, id := range []string{"a", "b", "c"} {
		start(t, runs, id, digestOf(1))
	}
	start(t, runs, "other", digestOf(2))
	sent := store.Operation{ID: "op", RunID: "b", Path: "w", Digest: "d", Status: store.OpSent, Attempt: 1}
	if err := runs.CreateOperation(sent); err != nil {
		t.Fatal(err)
	}
	engine := &ending{runs: runs, to: store.RunStopped}
	choice := pinning.Choice{Runs: runs, Kept: &shelf{}, Ends: engine}
	got, err := choice.Do(t.Context(), asks(gateevent.Cancel, digestOf(1)))
	if err != nil || got.Ended != 2 || !slices.Equal(got.Stays, []string{"b"}) || got.More {
		t.Fatalf("AC-104 the cancel gave %+v, %v", got, err)
	}
	if !strings.HasPrefix(engine.who, "sara") {
		t.Errorf("AC-104 the runs were ended by %q", engine.who)
	}
	if run, _, _ := runs.LoadRun("other"); run.Status != store.RunWaiting {
		t.Errorf("AC-104 a run of another release is %s", run.Status)
	}
}

// AC-8: the cancel of a pinned release ends runs that were never held, so it must not ask for held runs only.
func TestAC8ThePinnedCancelReachesRunsThatWereNeverHeld(t *testing.T) {
	runs := memory.New()
	start(t, runs, "a", digestOf(1))
	engine := &ending{runs: runs, to: store.RunStopped}
	choice := pinning.Choice{Runs: runs, Kept: &shelf{}, Ends: engine}
	got, err := choice.Do(t.Context(), asks(gateevent.Cancel, digestOf(1)))
	if err != nil || got.Ended != 1 || engine.heldOnly {
		t.Errorf("AC-8 the cancel gave %+v (%v), held runs only: %v", got, err, engine.heldOnly)
	}
}

// @obligation AC-104
func TestAC104OneCancelGoesThroughFiveHundredRunsAndSaysMoreAreLeft(t *testing.T) {
	runs := memory.New()
	for n := range pinning.MostRuns + 1 {
		start(t, runs, fmt.Sprintf("r%04d", n), digestOf(1))
	}
	choice := pinning.Choice{Runs: runs, Kept: &shelf{}, Ends: &ending{runs: runs, to: store.RunStopped}}
	if got, err := choice.Do(t.Context(), asks(gateevent.Cancel, digestOf(1))); err != nil || !got.More ||
		got.Ended != pinning.MostRuns {
		t.Fatalf("AC-104 the first cancel gave %d ended, more %v, %v", got.Ended, got.More, err)
	}
	if got, err := choice.Do(t.Context(), asks(gateevent.Cancel, digestOf(1))); err != nil || got.More || got.Ended != 1 {
		t.Fatalf("AC-104 the second cancel gave %+v, %v", got, err)
	}
}

func TestAC104ACancelThatCannotReadOrEndARunNamesIt(t *testing.T) {
	runs := memory.New()
	start(t, runs, "a", digestOf(1))
	well := &ending{runs: runs, to: store.RunStopped}
	for name, choice := range map[string]pinning.Choice{
		"the list":   {Runs: unread{Store: runs, list: errGone}, Ends: well},
		"the writes": {Runs: unread{Store: runs, writes: errGone}, Ends: well},
		"the end":    {Runs: runs, Ends: &ending{fails: errGone}},
	} {
		got, err := choice.Do(t.Context(), asks(gateevent.Cancel, digestOf(1)))
		if !errors.Is(err, errGone) || got.Ended != 0 {
			t.Errorf("AC-104 with %s failing the cancel gave %+v, %v", name, got, err)
		}
	}
	finished := pinning.Choice{Runs: runs, Ends: &ending{runs: runs, to: store.RunCompleted}}
	if got, err := finished.Do(t.Context(), asks(gateevent.Cancel, digestOf(1))); err != nil || got.Ended != 0 {
		t.Errorf("AC-104 a run that finished meanwhile gave %+v, %v", got, err)
	}
}
