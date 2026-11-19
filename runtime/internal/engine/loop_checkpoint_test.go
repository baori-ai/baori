package engine_test

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/checkpoints"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func (b *bench) withBook(book checkpoints.Book) *engine.Engine {
	return engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, IDs: b.ids, Logger: slog.New(slog.DiscardHandler), Checkpoints: book,
	})
}

func (b *bench) gatheringN(n int) {
	skus := make([]string, n)
	for i := range skus {
		skus[i] = fmt.Sprintf("s%04d", i)
	}
	b.gathering(skus...)
}

func checkpointCounts(b *bench, runID string) string {
	var found []any
	for _, event := range b.events(runID) {
		if event.Name == events.NameLoopCheckpoint {
			found = append(found, event.Value["count"])
		}
	}
	return fmt.Sprint(found)
}

func TestAC32AC2AnEachOf1200ItemsWritesCheckpointsAt500And1000AndItsEnd(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gatheringN(1200)
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
			},
		})
		book := checkpoints.NewInside()
		e := b.withBook(book)
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, gatherStep, eachStep)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if got := checkpointCounts(b, runID); got != "[500 1000 1200]" {
			t.Errorf("checkpoints at %v, want 500, 1000 and 1200", got)
		}
		cp, _, _ := book.Checkpoint(context.Background(), runID, "checked")
		items, _ := book.Items(context.Background(), runID, "checked")
		if cp.Status != checkpoints.Finished || len(items) != 1200 || b.status(runID) != store.RunCompleted {
			t.Errorf("the loop ended as %+v with %d items, run %s", cp, len(items), b.status(runID))
		}
		if b.stepResult(runID, "checked/s0999.inspect").Status != events.StatusDone {
			t.Error("an inner result written with a checkpoint is not kept")
		}
		b.expectValidStream(runID)
	})
}

// crashing counts each item's runs of the reduce, and the first time it reaches the item at stop it blocks until the
// test lets it go, as a guard process that dies there never comes back.
type crashing struct {
	mu   sync.Mutex
	runs map[string]int
	stop string
	hold chan struct{}
	once atomic.Bool
}

func (c *crashing) script() workertest.Script {
	return workertest.Script{Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		sku, _ := itemOf(req)["sku"].(string)
		if sku == c.stop && c.once.CompareAndSwap(false, true) {
			select {
			case <-c.hold:
			case <-ctx.Done():
			}
			return wire.ExecuteResponse{}, &wire.CallError{Message: "the process died"}
		}
		c.mu.Lock()
		c.runs[sku]++
		c.mu.Unlock()
		carried, _ := req.Context["carried"].(map[string]any)
		total := carried[totalKey].(float64) + itemOf(req)["n"].(float64)
		return wire.ExecuteResponse{Output: map[string]any{totalKey: total}}, nil
	}}
}

func TestAC1AReduceKilledAfterACheckpointContinuesFromItAndNoItemBeforeItRunsTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		b.gatheringN(1200)
		c := &crashing{runs: map[string]int{}, stop: "s0700", hold: make(chan struct{})}
		b.stub.On("running.add", c.script())
		book := checkpoints.NewInside()
		dying := b.withBook(book)
		runID, err := dying.Start(engine.StartRequest{Plan: planOf(t, gatherStep, reduceStep)})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		after := b.withBook(book)
		if err := after.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		after.Wait()
		got := b.stepResult(runID, "running").Output
		want := map[string]any{totalKey: 1200.0 * 1201 / 2}
		if !reflect.DeepEqual(got, want) || b.status(runID) != store.RunCompleted {
			t.Errorf("after the restart the run is %s with %v, want %v", b.status(runID), got, want)
		}
		c.mu.Lock()
		for i := range 500 {
			if n := c.runs[fmt.Sprintf("s%04d", i)]; n != 1 {
				t.Errorf("item %d before the checkpoint ran %d times", i, n)
			}
		}
		c.mu.Unlock()
		after.Close()
		close(c.hold)
		dying.Close()
	})
}

// unreadable is a checkpoint book that cannot be read, counting what is saved over the checkpoint it could not read.
type unreadable struct {
	checkpoints.Book
	saved *atomic.Int32
}

func (u unreadable) Save(ctx context.Context, cp checkpoints.Checkpoint, items []checkpoints.Item) error {
	u.saved.Add(1)
	return u.Book.Save(ctx, cp, items)
}

func (unreadable) Checkpoint(context.Context, string, string) (checkpoints.Checkpoint, bool, error) {
	return checkpoints.Checkpoint{}, false, checkpoints.ErrUnreachable
}

func TestAC1ALoopWhoseCheckpointCannotBeReadFailsItsRunBeforeDrivingAnyItem(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.gatheringN(3)
		var driven atomic.Int32
		b.stub.On(inspectPath, workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				driven.Add(1)
				return wire.ExecuteResponse{Output: map[string]any{"ok": true}}, nil
			},
		})
		var saved atomic.Int32
		e := b.withBook(unreadable{Book: checkpoints.NewInside(), saved: &saved})
		defer e.Close()
		runID, err := e.Start(engine.StartRequest{Plan: planOf(t, gatherStep, eachStep)})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		if n := driven.Load(); n != 0 || b.status(runID) != store.RunFailed {
			t.Errorf("the run is %s after driving %d items, want failed with none", b.status(runID), n)
		}
		if n := saved.Load(); n != 0 {
			t.Errorf("%d checkpoints were written over the one that could not be read", n)
		}
		if got := b.stepResult(runID, "checked").Error; !strings.Contains(got, "reading the checkpoint of loop checked") {
			t.Errorf("the loop failed with %q", got)
		}
	})
}
