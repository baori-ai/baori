package engine_test

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/slice"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// wide is a policy a cloud package might plug in: many lanes everywhere and never a hand-over.
type wide struct{ slice.Standard }

func (wide) LanesAllowed(slice.LoopRef, slice.LaneSignals) int { return 6 }

func (b *bench) withSlices(policy slice.Policy) *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Slices: policy,
	})
}

func (b *bench) busyAt(path string) *busy {
	running := &busy{}
	b.stub.On(path, workertest.Script{
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			defer running.enter()()
			carried, _ := req.Context["carried"].(map[string]any)
			return wire.ExecuteResponse{Output: map[string]any{totalKey: carried[totalKey]}}, nil
		},
	})
	return running
}

func TestAc21Ac22APluggedPolicyGivesAForEachItsLanesAndAReduceStillOne(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gathering("a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
		each, reduce := b.busyAt(inspectPath), b.busyAt("running.add")
		e := b.withSlices(wide{})
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, gatherStep, eachStep, reduceStep)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if b.status(runID) != store.RunCompleted || each.most.Load() != 6 || reduce.most.Load() != 1 {
			t.Errorf("status %s, for each %d at once, reduce %d at once; want done, 6 and 1",
				b.status(runID), each.most.Load(), reduce.most.Load())
		}
	})
}

// A plan under the test-fast profile hands over once its 45 second slice has run (two steps of 40 seconds), though its
// invocation has an hour left; the same plan with no profile stays.
func TestTheTestFastProfileHandsOverAfterItsSliceOnAnInvocationWithAnEnd(t *testing.T) {
	for profile, hands := range map[string]bool{`"profile":"test-fast",`: true, ``: false} {
		inBubble(t, func(b *bench) {
			armed, calls := &wakestest.Recorder{}, &atomic.Int32{}
			e := b.invocation(time.Now().Add(time.Hour), armed, calls)
			defer e.Close()
			text := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},` + profile + `"steps":[` +
				longRead + `,` + longAgain + `,` + afterStep + `]}`
			runID, err := e.Start(engine.StartRequest{Plan: decodePlan(t, text)})
			if err != nil {
				t.Fatal(err)
			}
			e.Wait()
			want := store.RunCompleted
			if hands {
				want = store.RunRunning
			}
			expect(t, "status with "+profile, b.status(runID), want)
			expect(t, "continue wakes", continues(armed), map[bool]int{true: 1, false: 0}[hands])
		})
	}
}
