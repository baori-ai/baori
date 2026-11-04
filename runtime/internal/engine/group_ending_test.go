package engine_test

import (
	"context"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	realCause = "the real cause"
	slowRead  = `{"id":"slow","kind":"tool","tool":"look","access":"read"}`
	slowPath  = "g.slow"
)

// heldEndings holds a slow read and a failing read over the real client until the test lets each go.
type heldEndings struct {
	slow chan struct{}
	boom chan struct{}
}

func holdEndings(b *bench) heldEndings {
	held := heldEndings{slow: make(chan struct{}), boom: make(chan struct{})}
	b.stub.On(slowPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-held.slow
			return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
		},
	})
	b.stub.On(failingPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-held.boom
			return wire.ExecuteResponse{}, &wire.CallError{Message: realCause}
		},
	})
	return held
}

func expectTheRealEnding(b *bench, runID string) {
	b.t.Helper()
	last := lastEvent(b.t, b.events(runID))
	expect(b.t, "the last event", last.Type, events.TypeRunFinished)
	expect(b.t, "outcome", last.Outcome, events.OutcomeFailed)
	expect(b.t, "run status", b.status(runID), store.RunFailed)
	if got := b.stepResult(runID, "g").Error; !strings.Contains(got, realCause) {
		b.t.Errorf("the group says %q, want %q", got, realCause)
	}
}

func TestAChildTheGroupCutOffDoesNotOutrankTheRealFailureInEitherOrder(t *testing.T) {
	orders := map[string]func(*bench, string, heldEndings){
		"the failure first": func(b *bench, runID string, held heldEndings) {
			close(held.boom)
			awaitFinished(b, runID, failingPath)
			b.engine.Wait()
			close(held.slow)
		},
		"the slow child first": func(b *bench, runID string, held heldEndings) {
			close(held.slow)
			awaitFinished(b, runID, slowPath)
			close(held.boom)
			b.engine.Wait()
		},
	}
	for name, order := range orders {
		t.Run(name, func(t *testing.T) {
			b, _ := overHTTP(t)
			held := holdEndings(b)
			group := `{"id":"g","kind":"parallel","steps":[` + slowRead + `,` + failingRead + `]}`
			runID := b.start(planOf(t, group), nil)
			order(b, runID, held)
			expectTheRealEnding(b, runID)
		})
	}
}

func TestAChildCutOffInsideANestedGroupDoesNotOutrankTheRealFailure(t *testing.T) {
	b, _ := overHTTP(t)
	held := holdEndings(b)
	b.stub.On("g.nest.slow", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			<-held.slow
			return wire.ExecuteResponse{Output: "late"}, nil
		},
	})
	nested := `{"id":"nest","kind":"sequence","steps":[` + slowRead + `]}`
	group := `{"id":"g","kind":"parallel","steps":[` + nested + `,` + failingRead + `]}`
	runID := b.start(planOf(t, group), nil)
	close(held.boom)
	b.engine.Wait()
	close(held.slow)
	expectTheRealEnding(b, runID)
}

func TestAWriteThatDidNotStartDoesNotOutrankTheFailureThatStoppedIt(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.child.check", workertest.Script{Condition: answerOnceTheRestHaveSettled})
		b.stub.On(failingPath, workertest.Script{Execute: alwaysFailsWith(&wire.CallError{Message: realCause})})
		child := `{"id":"child","kind":"sequence","steps":[` + plainGate + `,` + loneWrite + `]}`
		group := `{"id":"g","kind":"parallel","steps":[` + child + `,` + failingRead + `]}`
		runID := b.runToRest(planOf(t, group), nil)
		expectTheRealEnding(b, runID)
	})
}

// The write parks, so the group is driven again after the settlement. By then the cut-off child is a saved result, and
// it must still not outrank the real failure.
func TestACutOffChildStaysCutOffOnAResume(t *testing.T) {
	b, _ := overHTTP(t)
	held := holdEndings(b)
	inFlight := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	b.stub.On(groupRefundPath, workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			close(inFlight)
			<-release
			return wire.ExecuteResponse{}, nil
		},
	})
	group := `{"id":"g","kind":"parallel","steps":[` + slowRead + `,` + failingRead + `,` + loneWrite + `]}`
	runID := b.start(planOf(t, group), nil)
	<-inFlight
	close(held.boom)
	b.engine.Wait()
	close(held.slow)
	expect(t, "status", b.status(runID), store.RunParked)
	settled := engine.Settlement{OperationID: parkedOperation(b), Happened: true, By: personName}
	if _, err := b.engine.Settle(runID, settled); err != nil {
		t.Fatalf("settle: %v", err)
	}
	b.engine.Wait()
	expectTheRealEnding(b, runID)
}
