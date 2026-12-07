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
// TestAC13ARunAdmittedButNotRecordedIsGivenBack proves Unadmit is told the plan of a run AdmitPlan admitted that the
// store could not record, so a count AdmitPlan kept is given back, and is not told of a run that was recorded or one
// AdmitPlan refused.
func TestAC13ARunAdmittedButNotRecordedIsGivenBack(t *testing.T) {
	inBubble(t, func(b *bench) {
		runs := &unrecorded{Store: b.store}
		refused := errors.New("the day's runs are used up")
		var admitted, given atomic.Int32
		var refuse atomic.Bool
		e := unadmitEngine(b, runs, func(*plan.Plan) error {
			if refuse.Load() {
				return refused
			}
			admitted.Add(1)
			return nil
		}, &given)
		counted(b, "first", &atomic.Int32{}, nil)
		runs.broken.Store(true)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); err == nil {
			t.Fatal("a run the store could not record started")
		}
		if admitted.Load() != 1 || given.Load() != 1 {
			t.Fatalf("admitted %d and gave back %d, want one of each", admitted.Load(), given.Load())
		}
		runs.broken.Store(false)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		refuse.Store(true)
		if _, err := e.Start(engine.StartRequest{Plan: planOf(b.t, firstTool)}); !errors.Is(err, refused) {
			t.Fatalf("got %v, want the AdmitPlan refusal", err)
		}
		if given.Load() != 1 {
			t.Fatalf("gave back %d, want only the run that was not recorded", given.Load())
		}
	})
}

// unadmitEngine is an engine over runs with the AdmitPlan given, whose Unadmit counts each plan it is told in given
// and fails the test on a plan with no agent.
func unadmitEngine(b *bench, runs store.Store, admit func(*plan.Plan) error, given *atomic.Int32) *engine.Engine {
	b.t.Helper()
	e := engine.New(engine.Options{
		Store: runs, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		AdmitPlan: admit,
		Unadmit: func(p *plan.Plan) {
			if p == nil || p.Agent == "" {
				b.t.Errorf("Unadmit was told %v", p)
			}
			given.Add(1)
		},
	})
	b.t.Cleanup(e.Close)
	return e
}
