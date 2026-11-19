package engine_test

import (
	"context"
	"fmt"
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

const (
	madePath = "made.create"
	makeStep = `{"id":"made","kind":"each","reads":["gather.lines"],"itemKey":"sku",` +
		`"steps":[{"id":"create","kind":"tool","tool":"create-record","access":"write",` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}]}`
)

// provider is a fake outside system that creates one record per operation id, as a provider that honours a same-id
// retry does, and counts every request it is sent. The first time it is sent the stop item it creates the record and
// then holds the answer until the test lets it go, as a guard process that dies after the send never hears back.
type provider struct {
	mu      sync.Mutex
	made    map[string]int
	sent    map[string]int
	stop    string
	hold    chan struct{}
	stopped atomic.Bool
}

func (p *provider) script() workertest.Script {
	return workertest.Script{Execute: func(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
		sku, _ := itemOf(req)["sku"].(string)
		p.mu.Lock()
		p.sent[sku]++
		if p.made[req.OperationID] == 0 {
			p.made[req.OperationID] = 1
		}
		p.mu.Unlock()
		if sku == p.stop && p.stopped.CompareAndSwap(false, true) {
			select {
			case <-p.hold:
			case <-ctx.Done():
			}
			return wire.ExecuteResponse{}, &wire.CallError{Message: "the process died"}
		}
		return wire.ExecuteResponse{Output: map[string]any{"record": "r-" + sku}}, nil
	}}
}

func TestAC33AC3ACrashMidBatchInALoopCreatesNoOutsideRecordTwice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t)
		b.engine.Close()
		b.gatheringN(700)
		p := &provider{made: map[string]int{}, sent: map[string]int{}, stop: "s0600", hold: make(chan struct{})}
		b.stub.On(madePath, p.script())
		book := checkpoints.NewInside()
		dying := b.withBook(book)
		runID, err := dying.Start(engine.StartRequest{Plan: planOf(t, gatherStep, makeStep)})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		after := b.withBook(book)
		if err := after.ResumeLapsed(); err != nil {
			t.Fatal(err)
		}
		after.Wait()
		if b.status(runID) != store.RunCompleted || len(p.made) != 700 {
			t.Fatalf("after the restart the run is %s with %d records made, want 700", b.status(runID), len(p.made))
		}
		for i := range 700 {
			sku := fmt.Sprintf("s%04d", i)
			if want := 1 + boolInt(sku == p.stop); p.sent[sku] != want {
				t.Errorf("item %s was sent %d times, want %d", sku, p.sent[sku], want)
			}
		}
		got := b.stepResult(runID, "made/s0650.create")
		if got.Status != events.StatusDone || fmt.Sprint(got.Output) != "map[record:r-s0650]" {
			t.Errorf("an item done before the crash gives %+v after it", got)
		}
		after.Close()
		close(p.hold)
		dying.Close()
	})
}

func boolInt(yes bool) int {
	if yes {
		return 1
	}
	return 0
}
