package engine_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	screenStep    = `{"id":"screen","kind":"code"}`
	siblingReader = `{"id":"large","kind":"approval","approvers":["lead"],"via":{"email":true},"binds":"refund",` +
		`"condition":{"reads":["screen.risky"]}}`
	siblingSentence = "the plan is refused: Large reads screen inside the g group; move it after the group"
)

// offer starts a run the way a plan that is refused would never be started, and says what came of it.
func offer(b *bench, steps ...string) error {
	b.t.Helper()
	_, err := b.engine.Start(engine.StartRequest{Plan: planOf(b.t, steps...), Input: nil})
	b.engine.Wait()
	return err
}

// The sibling answers only once the approval's condition has been asked and answered false. Before the fix the skip
// goes through and the bound write outside the group is sent; after it, the plan never starts.
func TestAnApprovalInAParallelGroupCannotEvaluateBeforeASiblingItReadsHasFinished(t *testing.T) {
	inBubble(t, func(b *bench) {
		t := b.t
		asked := make(chan struct{})
		b.stub.On("g.large", workertest.Script{
			Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
				close(asked)
				return wire.ConditionResponse{Result: false}, nil
			},
		})
		b.stub.On("g.screen", workertest.Script{
			Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
				<-asked
				synctest.Wait()
				return wire.ExecuteResponse{Output: map[string]any{riskyField: true}}, nil
			},
		})
		group := `{"id":"g","kind":"parallel","steps":[` + screenStep + `,` + siblingReader + `]}`
		err := offer(b, group, loneWrite)
		if !errors.Is(err, engine.ErrRefused) || err.Error() != siblingSentence {
			t.Errorf("got %v, want %q", err, siblingSentence)
		}
		expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
		approvals, _ := b.store.PendingApprovals()
		expect(t, "approvals", len(approvals), 0)
	})
}
