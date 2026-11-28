package engine_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// gatheredLines is where the gathered list sits in the gather step's output.
const gatheredLines = "lines"

// padded is a gathered list of n items big enough that a loop's items share it by digest (FR-18).
func padded(n int) map[string]any {
	values := make([]any, n)
	for i := range values {
		values[i] = map[string]any{"sku": fmt.Sprintf("s%05d", i), "n": float64(i + 1), "note": strings.Repeat("x", 80)}
	}
	return map[string]any{gatheredLines: values}
}

// readsEveryLine scripts the loop's inner step to read the whole gathered list from its context, as step code may,
// and records how many lines each item saw.
func readsEveryLine(stub *workertest.Stub, seen *[]int, mu *sync.Mutex, first func()) {
	once := sync.Once{}
	stub.On(inspectPath, workertest.Script{
		Execute: func(_ context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			gathered, _ := req.Context["gather"].(map[string]any)
			all, _ := gathered[gatheredLines].([]any)
			mu.Lock()
			*seen = append(*seen, len(all))
			mu.Unlock()
			once.Do(first)
			return wire.ExecuteResponse{Output: map[string]any{doubled: itemOf(req)["n"].(float64) * 2}}, nil
		},
	})
}

func gatheredBy(stub *workertest.Stub, n int) {
	stub.On("gather", workertest.Script{
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: padded(n)}, nil
		},
	})
}

// workerBytes runs a for each over n items against the stub through the real client and gives the request bytes the
// worker was sent.
func workerBytes(t *testing.T, n int) int64 {
	t.Helper()
	b, _ := overHTTP(t)
	gatheredBy(b.stub, n)
	var seen []int
	readsEveryLine(b.stub, &seen, &sync.Mutex{}, func() {})
	runID := b.runToRest(planOf(t, gatherStep, eachStep), nil)
	if got := b.status(runID); got != store.RunCompleted {
		t.Fatalf("the run at %d items: got %s", n, got)
	}
	for _, lines := range seen {
		if lines != n {
			t.Fatalf("an item read %d lines of the gathered list, want all %d", lines, n)
		}
	}
	return b.stub.Received()
}

// @obligation AC-38
// TestAC38WorkerBytesGrowLinearly finds worker bytes growing linearly with the items of a loop (SD-12).
func TestAC38WorkerBytesGrowLinearly(t *testing.T) {
	at200, at400 := workerBytes(t, 200), workerBytes(t, 400)
	t.Logf("worker bytes: %d at 200 items, %d at 400 items", at200, at400)
	if float64(at400) > 2.2*float64(at200) {
		t.Errorf("worker bytes at 400 items are %.2f times those at 200, want at most 2.2", float64(at400)/float64(at200))
	}
}

// forgetful is a worker that says it holds each context and keeps none, as one that keeps restarting would.
type forgetful struct{ *workertest.Stub }

func (f forgetful) Hold(ctx context.Context, req wire.HoldRequest) (wire.HoldResponse, error) {
	resp, err := f.Stub.Hold(ctx, req)
	f.Forget()
	return resp, err
}

// noHolder is a worker of before FR-18, which cannot hold a context.
type noHolder struct{ engine.Worker }

// @obligation AC-39
// TestAC39ContextUnknownResendsFullContext finds a worker that lost its context getting it again, and step code
// reading every earlier value (SD-12).
func TestAC39ContextUnknownResendsFullContext(t *testing.T) {
	const n = 60
	stub := func(s *workertest.Stub) engine.Worker { return s }
	cases := []struct {
		name  string
		over  func(*workertest.Stub) engine.Worker
		lost  bool
		holds func(holds, unknown int) bool
	}{
		{
			name: "a worker that lost its context once gets it again", over: stub, lost: true,
			holds: func(holds, unknown int) bool { return holds >= 2 && unknown >= 1 },
		},
		{
			name:  "a worker that never keeps it gets the full context on the call",
			over:  func(s *workertest.Stub) engine.Worker { return forgetful{s} },
			holds: func(holds, unknown int) bool { return holds > 1 && unknown >= 2 },
		},
		{
			name:  "a worker that cannot hold one gets the full context on every call",
			over:  func(s *workertest.Stub) engine.Worker { return noHolder{s} },
			holds: func(holds, unknown int) bool { return holds == 0 && unknown == 0 },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := itemsReadEveryLine(t, n, tc.over, tc.lost)
			if holds, unknown := b.stub.Holds(); !tc.holds(holds, unknown) {
				t.Errorf("holds %d and context-unknown answers %d", holds, unknown)
			}
			expect(t, "runs the worker still holds a context for after the drive", b.stub.HeldRuns(), 0)
		})
	}
}

// itemsReadEveryLine runs a for each over n items on the worker given, its first item making the worker lose its
// contexts when lost is set, and holds that the run completed with every item reading the whole gathered list.
func itemsReadEveryLine(t *testing.T, n int, over func(*workertest.Stub) engine.Worker, lost bool) *bench {
	t.Helper()
	b := &bench{t: t, stub: workertest.New(), store: memory.New(), hub: events.NewHub(), ids: &countingIDs{}}
	b.engine = engineOn(b, over(b.stub))
	t.Cleanup(b.engine.Close)
	gatheredBy(b.stub, n)
	var seen []int
	lose := func() {}
	if lost {
		lose = b.stub.Forget
	}
	readsEveryLine(b.stub, &seen, &sync.Mutex{}, lose)
	runID := b.runToRest(planOf(t, gatherStep, eachStep), nil)
	expect(t, "status", b.status(runID), store.RunCompleted)
	expect(t, "items run", len(seen), n)
	for _, lines := range seen {
		expect(t, "lines each item read", lines, n)
	}
	return b
}
