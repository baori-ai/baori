package engine_test

import (
	"errors"
	"strings"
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

const manualWrite = `{"id":"manual","kind":"tool","tool":"manual-refund","access":"write"}`

// TD-01M6JRYPCP, AC-7: before the fix g.manual sent 99999 in the place of the approved g.refund with no approval.
func TestAC7AWriteInTheOrUseOfAGroupHoldingABoundWriteIsRefusedAtLoad(t *testing.T) {
	cases := []struct {
		name  string
		steps []string
	}{
		{"a sequence", []string{plainBind, `{"id":"g","kind":"sequence","orUse":` + manualWrite + `,"steps":[` +
			loneWrite + `]}`}},
		{"a sub-agent", []string{strings.Replace(subAgentPrefix+plainBind+`,`+loneWrite+subAgentSuffix,
			`"kind":"agent",`, `"kind":"agent","orUse":`+manualWrite+`,`, 1)}},
		{"a group whose fallback holds the write", []string{plainBind, `{"id":"g","kind":"sequence","orUse":` +
			`{"id":"h","kind":"sequence","steps":[` + manualWrite + `]},"steps":[` + loneWrite + `]}`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				b.stub.On("g.refund", workertest.Script{Map: mapRefundOf(140.0).Map, Execute: providerFails})
				b.stub.On("g.manual", mapRefundOf(99999.0))
				err := offer(b, tc.steps...)
				if !errors.Is(err, engine.ErrRefused) || !strings.Contains(err.Error(), "which an approval binds") {
					t.Errorf("got %v, want the plan refused for its fallback", err)
				}
				expect(t, "sends", len(b.stub.Calls()), 0)
			})
		})
	}
}

func TestAGroupWhoseFallbackDoesNotWriteStillLoads(t *testing.T) {
	inBubble(t, func(b *bench) {
		group := `{"id":"g","kind":"sequence","orUse":{"id":"note","kind":"code"},"steps":[` + loneWrite + `]}`
		if err := b.engine.Check(planOf(b.t, plainBind, group)); err != nil {
			b.t.Errorf("got %v, want the plan to load", err)
		}
	})
}
