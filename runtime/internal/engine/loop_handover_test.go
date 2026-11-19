package engine_test

import (
	"context"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// AC-7: under test-fast a long reduce on invocations with an end hands over at a checkpoint once its 45 second slice
// has run; each next invocation goes on from the bookmark, every item runs once, and the total is the uninterrupted one.
func TestAC7ALongLoopHandsOverInSlicesAtCheckpointsAndEndsAsOneUninterruptedRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gatheringN(300)
		var mu sync.Mutex
		runs := map[string]int{}
		b.stub.On("running.add", workertest.Script{
			Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				pass(time.Second)
				mu.Lock()
				runs[itemOf(req)["sku"].(string)]++
				mu.Unlock()
				carried, _ := req.Context["carried"].(map[string]any)
				total := carried[totalKey].(float64) + itemOf(req)["n"].(float64)
				return wire.ExecuteResponse{Output: map[string]any{totalKey: total}}, nil
			},
		})
		book, armed := checkpoints.NewInside(), &wakestest.Recorder{}
		text := `{"plan":1,"agent":"demo","version":"1.0.0","input":{},"profile":"test-fast","steps":[` +
			gatherStep + `,` + reduceStep + `]}`
		var runID string
		invocations := 0
		for ; invocations < 10 && (runID == "" || b.status(runID) != store.RunCompleted); invocations++ {
			e := engine.New(engine.Options{
				Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler),
				Wakes: armed, InvocationEnd: time.Now().Add(time.Hour), Checkpoints: book,
			})
			if runID == "" {
				started, err := e.Start(engine.StartRequest{Plan: decodePlan(t, text)})
				if err != nil {
					t.Fatal(err)
				}
				runID = started
			} else if err := e.ResumeLapsed(); err != nil {
				t.Fatal(err)
			}
			e.Wait()
			e.Close()
		}
		if invocations != 3 || continues(armed) != 2 {
			t.Errorf("the run took %d invocations and %d continue wakes, want 3 and 2", invocations, continues(armed))
		}
		got := b.stepResult(runID, "running").Output
		if want := map[string]any{totalKey: 300.0 * 301 / 2}; !reflect.DeepEqual(got, want) {
			t.Errorf("the total is %v, want %v", got, want)
		}
		for sku, n := range runs {
			if n != 1 {
				t.Errorf("%s ran %d times", sku, n)
			}
		}
		if got := checkpointCounts(b, runID); got != "[100 200 300 300]" {
			t.Errorf("checkpoints at %s, want a hand-over at 100 and 200, the last page and the loop's end", got)
		}
	})
}
