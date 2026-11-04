package engine_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	boomStep  = `{"id":"boom","kind":"code"}`
	lateStep  = `{"id":"late","kind":"code"}`
	deepGroup = `{"id":"nest","kind":"sequence","steps":[{"id":"deep","kind":"code"}]}`
	firstPath = "g.first"
	firstKey  = "first"
	deepPath  = "g.nest.deep"
)

// heldUntilCancelled finishes only when the group around it is cut off.
func heldUntilCancelled(ctx context.Context, _ wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	<-ctx.Done()
	return wire.ExecuteResponse{}, ctx.Err()
}

// failsWhenTheRestHaveSettled lets every sibling get as far as it can, then fails.
func failsWhenTheRestHaveSettled(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
	synctest.Wait()
	return wire.ExecuteResponse{}, &wire.CallError{Message: brokenMessage}
}

func TestAStepThatSucceededInAGroupThatLaterFailedKeepsItsKeyOnAResume(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(firstPath, outputs(map[string]any{riskyField: true}))
		b.stub.On(deepPath, outputs(map[string]any{"deep": true}))
		b.stub.On("g.late", workertest.Script{Execute: heldUntilCancelled})
		b.stub.On("g.boom", workertest.Script{Execute: failsWhenTheRestHaveSettled})
		group := `{"id":"g","kind":"parallel","optional":true,"steps":[` + codeA + `,` + deepGroup + `,` + lateStep + `,` +
			boomStep + `]}`
		runID := b.runToRest(planOf(t, group, plainAsk, afterStep), nil)
		expect(t, "status at the approval", b.status(runID), store.RunWaiting)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "final status", b.status(runID), store.RunCompleted)
		got := contextAfter(b)
		for _, key := range []string{firstKey, "deep"} {
			if got[key] == nil {
				t.Errorf("the next step's context has no %s: %v", key, got)
			}
		}
		expect(t, "first runs", len(b.stub.CallsTo(workertest.EndpointExecute, firstPath)), 1)
		expect(t, "deep runs", len(b.stub.CallsTo(workertest.EndpointExecute, deepPath)), 1)
	})
}

// contextAfter reads the context the step after the group was given.
func contextAfter(b *bench) map[string]any {
	b.t.Helper()
	calls := b.stub.CallsTo(workertest.EndpointExecute, "after")
	if len(calls) != 1 {
		b.t.Fatalf("got %d calls after the group, want 1", len(calls))
	}
	var req wire.ExecuteRequest
	decodeRaw(b.t, calls[0].Raw, &req)
	return req.Context
}

func TestAFailedGroupGivesAFallbacksAnswerUnderItsStepsKeyOnAResume(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		withFallback := `{"id":"first","kind":"code","orUse":{"id":"backup","kind":"code"}}`
		carried := `{"id":"carried","kind":"code","optional":true}`
		b.stub.On(firstPath, alwaysFails())
		b.stub.On("g.first.backup", outputs("from the fallback"))
		b.stub.On("g.carried", alwaysFails())
		b.stub.On("g.boom", alwaysFails())
		steps := withFallback + `,` + carried + `,` + boomStep
		group := `{"id":"g","kind":"sequence","optional":true,"steps":[` + steps + `]}`
		b.runToRest(planOf(t, group, plainAsk, afterStep), nil)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		got := contextAfter(b)
		expect(t, "the fallback's answer", got[firstKey], any("from the fallback"))
		value, present := got["carried"]
		if !present || value != nil {
			t.Errorf("carried: got %v (present %v), want null", value, present)
		}
		expect(t, "fallback runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.first.backup")), 1)
	})
}

func TestAResumeRunsNothingThatNeverRanInAFailedGroup(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On("g.boom", alwaysFails())
		group := `{"id":"g","kind":"sequence","optional":true,"steps":[` + codeA + `,` + boomStep + `,` + lateStep + `]}`
		b.runToRest(planOf(t, group, plainAsk, afterStep), nil)
		before := len(b.stub.CallsTo(workertest.EndpointExecute, firstPath))
		b.answer(pendingApproval(b).ID, approveWith(nil))
		got := contextAfter(b)
		if _, present := got["late"]; present {
			t.Errorf("a step that never ran has a key: %v", got)
		}
		expect(t, "never ran", len(b.stub.CallsTo(workertest.EndpointExecute, "g.late")), 0)
		expect(t, "first runs", len(b.stub.CallsTo(workertest.EndpointExecute, firstPath)), before)
		expect(t, "the failed child's runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.boom")), 1)
	})
}

func TestARunPausedAfterAParallelGroupResumesWithNothingRunTwice(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		b.stub.On(firstPath, outputs(map[string]any{riskyField: true}))
		b.stub.On("g.second", outputs("second"))
		group := `{"id":"g","kind":"parallel","steps":[` + codeA + `,` + codeB + `]}`
		runID := b.runToRest(planOf(t, group, plainAsk, afterStep), nil)
		expect(t, "status at the approval", b.status(runID), store.RunWaiting)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		got := contextAfter(b)
		for _, key := range []string{firstKey, "second"} {
			if got[key] == nil {
				t.Errorf("%s is missing from %v", key, got)
			}
		}
		expect(t, "first runs", len(b.stub.CallsTo(workertest.EndpointExecute, firstPath)), 1)
		expect(t, "second runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.second")), 1)
	})
}

func TestChildrenThatHadNotFinishedInAPausedGroupRunOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		first := `{"id":"seq","kind":"sequence","steps":[` + plainAsk + `,` + codeA + `]}`
		group := `{"id":"g","kind":"parallel","steps":[` + first + `,` + codeB + `]}`
		runID := b.runToRest(planOf(t, group, afterStep), nil)
		expect(t, "status at the approval", b.status(runID), store.RunWaiting)
		expect(t, "not yet run", len(b.stub.CallsTo(workertest.EndpointExecute, "g.seq.first")), 0)
		b.answer(pendingApproval(b).ID, approveWith(nil))
		expect(t, "final status", b.status(runID), store.RunCompleted)
		expect(t, "unfinished child runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.seq.first")), 1)
		expect(t, "finished child runs", len(b.stub.CallsTo(workertest.EndpointExecute, "g.second")), 1)
		expect(t, "next step runs", len(b.stub.CallsTo(workertest.EndpointExecute, "after")), 1)
	})
}
