package engine_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	lookedUp  = "looked.lookup"
	splitEach = `{"id":"looked","kind":"each","reads":["gather.lines"],"itemKey":"sku",` +
		`"steps":[{"id":"lookup","kind":"tool","tool":"lookup","access":"read"}]}`
	quickFirst    = "both.quick.q1"
	quickSecond   = "both.quick.q2"
	slowInFlight  = "both.slow"
	splitBranches = `{"id":"both","kind":"parallel","steps":[` +
		`{"id":"quick","kind":"agent","agent":"quick","plan":{"plan":1,"agent":"quick","version":"1.0.0","steps":[` +
		`{"id":"q1","kind":"tool","tool":"t","access":"read"},{"id":"q2","kind":"tool","tool":"t","access":"read"}]}},` +
		`{"id":"slow","kind":"tool","tool":"t","access":"read"}]}`
)

// splitInvocation is an engine whose invocation ends at end, a for each loop's items one at a time, arming its wakes
// in armed; a zero end is a server.
func (b *bench) splitInvocation(end time.Time, armed *wakestest.Recorder) *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
		Mode: engine.ModeLive, Wakes: armed, InvocationEnd: end, Lanes: slice.Lanes{InOrder: true},
	})
}

// taking scripts a step that takes the given time and answers with the item it ran for.
func taking(d time.Duration, calls *atomic.Int32) workertest.Script {
	return script(func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		calls.Add(1)
		pass(d)
		return wire.ExecuteResponse{Output: map[string]any{"for": itemOf(req)["sku"]}}, nil
	})
}

// resumed runs the next invocation, with fifteen minutes left, from the record, as a continue wake does.
func (b *bench) resumed(armed *wakestest.Recorder) {
	b.t.Helper()
	next := b.splitInvocation(time.Now().Add(15*time.Minute), armed)
	defer next.Close()
	if err := next.ResumeLapsed(); err != nil {
		b.t.Fatal(err)
	}
	next.Wait()
}

func (b *bench) executed(path string) int {
	return len(b.stub.CallsTo(workertest.EndpointExecute, path))
}

// unsplitLoop runs the loop plan on a server, where nothing splits, and gives the loop's output.
func unsplitLoop(t *testing.T) any {
	t.Helper()
	var output any
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c")
		b.stub.On(lookedUp, taking(40*time.Second, &atomic.Int32{}))
		e := b.splitInvocation(time.Time{}, &wakestest.Recorder{})
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(b.t, gatherStep, splitEach)})
		if err != nil {
			b.t.Fatal(err)
		}
		e.Wait()
		output = b.stepResult(runID, "looked").Output
	})
	return output
}

// AC-27 (LW-09): a for each of three items whose second item crosses the 60 s boundary splits before the third,
// keeping the run running with one continue wake; the next invocation calls the first item's tool no more and gives
// the output an unsplit run gives.
func TestAC27AForEachSplitAtItsChildBoundaryResumesWithoutRerunningAndMatchesAnUnsplitRun(t *testing.T) {
	want := unsplitLoop(t)
	inBubble(t, func(b *bench) {
		t := b.t
		b.gathering("a", "b", "c")
		b.stub.On(lookedUp, taking(40*time.Second, &atomic.Int32{}))
		armed := &wakestest.Recorder{}
		first := b.splitInvocation(time.Now().Add(110*time.Second), armed)
		runID, err := first.Start(engine.StartRequest{Plan: planOf(t, gatherStep, splitEach)})
		if err != nil {
			t.Fatal(err)
		}
		first.Wait()
		first.Close()
		expect(t, "status as the invocation ends", b.status(runID), store.RunRunning)
		expect(t, "items run before the split", b.executed(lookedUp), 2)
		expect(t, "continue wakes armed", continues(armed), 1)
		b.resumed(armed)
		expect(t, "status in the next invocation", b.status(runID), store.RunCompleted)
		expect(t, "the loop's tool calls over both invocations", b.executed(lookedUp), 3)
		ranFor := map[any]int{}
		for _, call := range b.stub.CallsTo(workertest.EndpointExecute, lookedUp) {
			var req wire.ExecuteRequest
			_ = json.Unmarshal(call.Raw, &req)
			ranFor[itemOf(req)["sku"]]++
		}
		expect(t, "the first item's tool calls", ranFor["a"], 1)
		if got := b.stepResult(runID, "looked").Output; !reflect.DeepEqual(got, want) {
			t.Errorf("the split run gave %v, want the unsplit %v", got, want)
		}
		expect(t, "continue wakes once the run ended", continues(armed), 1)
	})
}

// AC-28 (LW-09): a parallel group whose quick branch reaches its child boundary with under a minute left while the slow
// branch is in flight waits for the slow branch, arms one continue wake only once its result is saved, resumes
// without running a finished child again, and a duplicate continue wake does nothing.
func TestAC28AParallelGroupSplitsOnlyWithNoBranchInFlightAndADuplicateContinueWakeDoesNothing(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		calls := &atomic.Int32{}
		b.stub.On(quickFirst, taking(40*time.Second, calls))
		b.stub.On(quickSecond, taking(time.Second, calls))
		b.stub.On(slowInFlight, taking(70*time.Second, calls))
		armed, savedAtArm := &wakestest.Recorder{}, ""
		var runID string
		armed.FailWith(func(wakestest.Call) error {
			_, steps, _ := b.store.LoadRun(runID)
			for _, res := range steps {
				if res.Path == slowInFlight {
					savedAtArm = res.Status
				}
			}
			return nil
		})
		first := b.splitInvocation(time.Now().Add(90*time.Second), armed)
		started, err := first.Start(engine.StartRequest{Plan: planOf(t, splitBranches, afterStep)})
		if err != nil {
			t.Fatal(err)
		}
		runID = started
		first.Wait()
		first.Close()
		expect(t, "status as the invocation ends", b.status(runID), store.RunRunning)
		expect(t, "the slow branch saved before the continue wake was armed", savedAtArm, events.StatusDone)
		expect(t, "the quick branch's second child before the split", b.executed(quickSecond), 0)
		expect(t, "continue wakes armed", continues(armed), 1)
		b.resumed(armed)
		expect(t, "status in the next invocation", b.status(runID), store.RunCompleted)
		expect(t, "every child ran once", [3]int{b.executed(quickFirst), b.executed(quickSecond), b.executed(slowInFlight)},
			[3]int{1, 1, 1})
		b.resumed(armed)
		expect(t, "tool calls after a duplicate continue wake", calls.Load(), int32(3))
		expect(t, "continue wakes after a duplicate continue wake", continues(armed), 1)
		expect(t, "status after a duplicate continue wake", b.status(runID), store.RunCompleted)
	})
}
