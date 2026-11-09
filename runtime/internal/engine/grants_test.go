package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	refundOnPayments = `{"id":"refund","kind":"tool","tool":"issue-refund","access":"write","connection":"payments"}`
	lookupOnShop     = `{"id":"order","kind":"tool","tool":"lookup-order","access":"read","connection":"shop"}`
)

func grantedPlan(grants, step string) string {
	head := `{"plan":1,"agent":"refund","version":"1.0.0",`
	if grants != "" {
		head += `"connections":` + grants + `,`
	}
	return head + `"steps":[` + step + `]}`
}

func TestAc8AToolOnAConnectionThePlanDoesNotGrantIsRefusedAndNeverRuns(t *testing.T) {
	cases := []struct {
		name, grants, step, sentence string
	}{
		{
			"no connections block", "", refundOnPayments,
			"refund runs tool issue-refund on connection payments, but its plan grants no connections. " +
				"Add connections: [payments:write] to agent.yaml and build again",
		},
		{
			"another connection granted", `["shop:read"]`, refundOnPayments,
			"refund runs tool issue-refund on connection payments with write access, which agent.yaml does not " +
				"grant. Add payments:write under connections and build again",
		},
		{
			"read granted for a write", `["payments:read"]`, refundOnPayments,
			"refund runs tool issue-refund on connection payments with write access, which agent.yaml does not " +
				"grant. Add payments:write under connections and build again",
		},
		{
			"write granted for a read", `["shop:write"]`, lookupOnShop,
			"refund runs tool lookup-order on connection shop with read access, which agent.yaml does not " +
				"grant. Add shop:read under connections and build again",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				runID := b.runToRest(decodePlan(t, grantedPlan(tc.grants, tc.step)), map[string]any{})
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "worker calls", len(b.stub.CallsTo(workertest.EndpointExecute, "refund"))+
					len(b.stub.CallsTo(workertest.EndpointExecute, "order")), 0)
				finished := typed(b.events(runID), events.TypeStepFinished)
				if len(finished) != 1 || !strings.HasSuffix(finished[0].Error, tc.sentence) {
					t.Fatalf("the refusal must be stated naming agent, tool and connection, got %+v", finished)
				}
				b.expectValidStream(runID)
			})
		})
	}
}

func TestAc8AToolOnAGrantedConnectionRuns(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.stub.On("order", outputs("value"))
		runID := b.runToRest(decodePlan(t, grantedPlan(`["shop:read"]`, lookupOnShop)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "worker calls", len(b.stub.CallsTo(workertest.EndpointExecute, "order")), 1)
	})
}

func TestAc8AnInlinedSubAgentRunsOnItsOwnGrantsNotItsParents(t *testing.T) {
	inBubble(t, func(b *bench) {
		sub := `{"id":"sub","kind":"agent","agent":"fraud","plan":{"plan":1,"agent":"fraud","version":"1.0.0",` +
			`"steps":[` + lookupOnShop + `]}}`
		runID := b.runToRest(decodePlan(t, grantedPlan(`["shop:read"]`, sub)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "worker calls", len(b.stub.CallsTo(workertest.EndpointExecute, "sub.order")), 0)
		finished := typed(b.events(runID), events.TypeStepFinished)
		if len(finished) == 0 || !strings.Contains(finished[0].Error, "fraud runs tool lookup-order on connection shop") {
			t.Fatalf("the sub-agent's tool must be refused on its own grants, got %+v", finished)
		}
	})
}
