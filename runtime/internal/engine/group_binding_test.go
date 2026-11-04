package engine_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	failingScreen    = `{"id":"screen","kind":"code","optional":true}`
	groupBindRefusal = "the plan is refused: Large binds refund outside the g group, whose condition can skip it; " +
		"move the approval or the write"
)

func conditionalGroup(inner string) string {
	return `{"id":"g","kind":"sequence","condition":{"reads":["screen.risky"]},"steps":[` + inner + `]}`
}

func TestAFalseOnAGroupCannotCountItsApprovalAsSkippedForAWriteOutsideIt(t *testing.T) {
	cases := []struct {
		name  string
		group string
	}{
		{"directly inside", conditionalGroup(plainBind)},
		{"deeper inside", conditionalGroup(`{"id":"h","kind":"sequence","steps":[` + plainBind + `]}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On("screen", alwaysFails())
				b.stub.On("g", workertest.Script{Condition: conditionFalse()})
				err := offer(b, failingScreen, tc.group, loneWrite)
				if !errors.Is(err, engine.ErrRefused) || err.Error() != groupBindRefusal {
					t.Errorf("got %v, want %q", err, groupBindRefusal)
				}
				expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, refundPath)), 0)
				outbox, err := b.store.Outbox()
				if err != nil {
					t.Fatalf("reading the outbox: %v", err)
				}
				expect(t, "outbox", len(outbox), 0)
			})
		})
	}
}
