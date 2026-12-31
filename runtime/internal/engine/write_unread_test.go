package engine_test

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
)

const (
	besidePath = "both.refund"
	besideLook = `{"id":"both","kind":"parallel","steps":[` +
		`{"id":"refund","kind":"tool","tool":"issue-refund","access":"write"},` +
		`{"id":"look","kind":"tool","tool":"look","access":"read"}]}`
	makeOnce = `{"id":"made","kind":"each","reads":["gather.lines"],"itemKey":"sku",` +
		`"steps":[{"id":"create","kind":"tool","tool":"create-record","access":"write"}]}`
)

// lostAnswer is the store of a guard process that dies as the answer of its write comes back, so the write stays sent.
type lostAnswer struct{ dyingStore }

func (s *lostAnswer) UpdateOperation(id string, outcome store.Outcome) error {
	if outcome.Status == store.OpDone {
		s.dead.Store(true)
	}
	return s.dyingStore.UpdateOperation(id, outcome)
}

// blind is a store that cannot list the unsettled writes so many times.
type blind struct {
	store.Store
	fails atomic.Int32
}

func (s *blind) Unresolved(runID string) ([]store.Operation, error) {
	if s.fails.Add(-1) >= 0 {
		return nil, errBroken
	}
	return s.Store.Unresolved(runID)
}

// blindProcess is a guard process whose first lists of unsettled writes fail.
func (b *bench) blindProcess(fails int32) *engine.Engine {
	over := &blind{Store: b.store}
	over.fails.Store(fails)
	return b.process(over, nil)
}

// A write that went out before the guard died is not sent again while the list of unsettled writes cannot be read. The
// run stays running with nothing recorded over the write, and the first sweep that can read the list parks it.
//
// @obligation AC-31
func TestAC31AWriteIsNotSentAgainWhileTheUnsettledWritesCannotBeRead(t *testing.T) {
	for name, tc := range map[string]struct {
		sent  string
		steps []string
	}{
		"a plain write":            {refundPath, []string{plainWrite, afterStep}},
		"a write beside a sibling": {besidePath, []string{besideLook, afterStep}},
		"a write in a loop":        {madePath, []string{gatherStep, makeOnce}},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				executeScript(b, "1042", refunded(false, nil))
				b.gathering("s1")
				for _, path := range []string{besidePath, "both.look", madePath} {
					b.stub.On(path, outputs(map[string]any{"id": refundMade}))
				}
				dying := b.process(&lostAnswer{dyingStore{Store: b.store}}, nil)
				defer dying.Close()
				runID, err := dying.Start(engine.StartRequest{Plan: planOf(b.t, tc.steps...)})
				if err != nil {
					b.t.Fatal(err)
				}
				dying.Wait()
				after := b.blindProcess(2)
				defer after.Close()
				for range 2 {
					b.sweepOnce(after)
					expect(b.t, "sends while the list cannot be read", b.sends(tc.sent), 1)
					expectLeftRunning(b, runID)
					expectOpen(b, runID, store.OpSent)
				}
				b.sweepOnce(after)
				expect(b.t, "sends once the list can be read", b.sends(tc.sent), 1)
				expect(b.t, "status", b.status(runID), store.RunParked)
				expectOpen(b, runID, store.OpUnknown)
			})
		})
	}
}

// A new run whose list cannot be read sends nothing either, and the next sweep sends its write once.
//
// @obligation AC-31
func TestAC31ANewRunWaitsForTheListAndSendsItsWriteOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		executeScript(b, "1042", refunded(false, nil))
		e := b.blindProcess(1)
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, plainWrite, afterStep)})
		if err != nil {
			b.t.Fatal(err)
		}
		e.Wait()
		expect(b.t, "sends while the list cannot be read", b.sends(refundPath), 0)
		expectLeftRunning(b, runID)
		b.sweepOnce(e)
		expect(b.t, "sends", b.sends(refundPath), 1)
		expect(b.t, "status", b.status(runID), store.RunCompleted)
		b.expectValidStream(runID)
	})
}

func (b *bench) sweepOnce(e *engine.Engine) {
	b.t.Helper()
	if err := e.ResumeLapsed(); err != nil {
		b.t.Fatal(err)
	}
	e.Wait()
}

func expectOpen(b *bench, runID, status string) {
	b.t.Helper()
	open, err := b.store.Unresolved(runID)
	if err != nil || len(open) != 1 || open[0].Status != status {
		b.t.Fatalf("the unsettled writes are %+v (%v), want one that is %s", open, err, status)
	}
}

// A branch wake runs nothing of its run either while the list cannot be read: it fails, so it is delivered again.
//
// @obligation AC-31
func TestAC31ABranchWakeFailsWhileTheUnsettledWritesCannotBeRead(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("both.b0", outputs(map[string]any{"id": refundMade}))
		b.stub.On("both.b1", outputs(map[string]any{"id": refundMade}))
		armed := &wakestest.Recorder{}
		runID := b.startAway(&invoked{}, armed, parallelOf(toolBranches(2)...))
		over := &blind{Store: b.store}
		over.fails.Store(1)
		e := engine.New(engine.Options{
			Store: over, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: discardLogger(), Mode: engine.ModeLive,
			Wakes: armed, BranchWakes: &invoked{},
		})
		defer e.Close()
		name := branchName(b.t, runID, 0)
		if err := e.HandleBranch(b.t.Context(), name); !errors.Is(err, errBroken) || b.sends("both.b0") != 0 {
			b.t.Fatalf("the wake gave %v after %d calls", err, b.sends("both.b0"))
		}
		if err := e.HandleBranch(b.t.Context(), name); err != nil || b.sends("both.b0") != 1 {
			b.t.Fatalf("the wake delivered again gave %v after %d calls", err, b.sends("both.b0"))
		}
	})
}
