package engine_test

import (
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// unrecorded is a store that cannot record a new run while broken is set.
type unrecorded struct {
	store.Store
	broken atomic.Bool
}

func (u *unrecorded) CreateRun(run store.Run) error {
	if u.broken.Load() {
		return errors.New("the run store is down")
	}
	return u.Store.CreateRun(run)
}

// @obligation AC-13
// TestAC13ARunAdmittedButNotRecordedIsGivenBack proves Unadmit is handed back exactly what AdmitPlan spent on a run
// the store could not record, so that count is given back, and is not told of a run that was recorded, one AdmitPlan
// refused or one AdmitPlan spent nothing on.
func TestAC13ARunAdmittedButNotRecordedIsGivenBack(t *testing.T) {
	inBubble(t, func(b *bench) {
		runs := &unrecorded{Store: b.store}
		refused := errors.New("the day's runs are used up")
		var admitted, given atomic.Int32
		var refuse, spendNothing atomic.Bool
		e := unadmitEngine(b, runs, func(*plan.Plan) (any, error) {
			switch {
			case refuse.Load():
				return nil, refused
			case spendNothing.Load():
				return nil, nil
			}
			return admitted.Add(1), nil
		}, &given)
		counted(b, "first", &atomic.Int32{}, nil)
		runs.broken.Store(true)
		startFails(t, e, nil)
		if admitted.Load() != 1 || given.Load() != 1 {
			t.Fatalf("admitted %d and gave back %d, want one of each", admitted.Load(), given.Load())
		}
		spendNothing.Store(true)
		startFails(t, e, nil)
		spendNothing.Store(false)
		runs.broken.Store(false)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		refuse.Store(true)
		startFails(t, e, refused)
		if given.Load() != 1 {
			t.Fatalf("gave back %d, want only the run that was spent on and not recorded", given.Load())
		}
	})
}

// startFails fails the test unless a new run on e is refused, with want when it is set.
func startFails(t *testing.T, e *engine.Engine, want error) {
	t.Helper()
	_, err := e.Start(engine.StartRequest{Plan: planOf(t, firstTool)})
	if err == nil || (want != nil && !errors.Is(err, want)) {
		t.Fatalf("got %v, want a refused start (%v)", err, want)
	}
}

// unadmitEngine is an engine over runs with the AdmitPlan given, whose Unadmit counts each spend it is handed back
// in given and fails the test on anything but the first spend.
func unadmitEngine(
	b *bench, runs store.Store, admit func(*plan.Plan) (any, error), given *atomic.Int32,
) *engine.Engine {
	b.t.Helper()
	e := engine.New(engine.Options{
		Store: runs, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		AdmitPlan: admit,
		Unadmit: func(spent any) {
			if spent != int32(1) {
				b.t.Errorf("Unadmit was handed %v, want what AdmitPlan spent", spent)
			}
			given.Add(1)
		},
	})
	b.t.Cleanup(e.Close)
	return e
}
