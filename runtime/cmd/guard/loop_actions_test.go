package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	makerAgent = "maker"
	makerItems = 600
	makerStop  = "s0550"
	makerPlan  = `{"plan":1,"agent":"maker","version":"1.0.0","input":{},"steps":[` +
		`{"id":"gather","kind":"code","step":"g"},` +
		`{"id":"made","kind":"each","reads":["gather.lines"],"itemKey":"sku","steps":[{"id":"create",` +
		`"kind":"tool","tool":"create-record","access":"write",` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}]}]}`
	makerRoute = `{"kind":"http","address":"/maker","agent":"maker","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
)

// connectorFake is the fake connector of the loop: it creates one record per operation id, as a provider that honours
// a same-id retry does, and counts each request. At the stop item it creates the record, tells the test and holds its
// answer, as a guard that dies after the send never hears back.
type connectorFake struct {
	mu      sync.Mutex
	records map[string]string
	sent    map[string]int
	reached chan struct{}
	hold    chan struct{}
	stopped bool
}

func (f *connectorFake) stub() *workertest.Stub {
	stub := workertest.New()
	gather := func(context.Context, workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
		found := make([]any, makerItems)
		for i := range found {
			found[i] = map[string]any{"sku": fmt.Sprintf("s%04d", i)}
		}
		return workerwire.ExecuteResponse{Output: map[string]any{"lines": found}}, nil
	}
	stub.On("gather", workertest.Script{Execute: gather})
	stub.On("made.create", workertest.Script{Execute: f.create})
	return stub
}

func (f *connectorFake) create(ctx context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
	item, _ := req.Context["item"].(map[string]any)
	sku, _ := item["sku"].(string)
	f.mu.Lock()
	f.sent[sku]++
	if _, made := f.records[req.OperationID]; !made {
		f.records[req.OperationID] = sku
	}
	first := sku == makerStop && !f.stopped
	f.stopped = f.stopped || first
	f.mu.Unlock()
	if first {
		close(f.reached)
		select {
		case <-f.hold:
		case <-ctx.Done():
		}
		return workerwire.ExecuteResponse{}, &workerwire.CallError{Message: "the process died"}
	}
	return workerwire.ExecuteResponse{Output: map[string]any{"record": "r-" + sku}}, nil
}

func TestAC33AC4ACrashMidBatchInALoopOnTheEmbeddedFileCreatesNoOutsideRecordTwice(t *testing.T) {
	g := newWakeGuard(t, map[string]string{makerAgent: makerPlan}, routesOf(makerRoute))
	f := &connectorFake{
		records: map[string]string{}, sent: map[string]int{}, reached: make(chan struct{}), hold: make(chan struct{}),
	}
	worker := httptest.NewServer(f.stub().Handler())
	t.Cleanup(worker.Close)
	g.options.Worker = worker.URL
	runID := dyingGuard(t, g, makerAgent, f.reached, f.hold)
	g.clock.Set(slotAt(9).Add(time.Hour))
	again := restartedGuard(t, g)
	run, _, err := again.LoadRun(runID)
	if err != nil || run.Status != store.RunCompleted {
		t.Fatalf("after the restart the run is %+v (%v)", run, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	made := map[string]int{}
	for _, sku := range f.records {
		made[sku]++
	}
	for i := range makerItems {
		sku := fmt.Sprintf("s%04d", i)
		if made[sku] != 1 {
			t.Errorf("item %s made %d outside records, want 1", sku, made[sku])
		}
		if i < 500 && f.sent[sku] != 1 {
			t.Errorf("item %s before the checkpoint was sent %d times", sku, f.sent[sku])
		}
	}
}
