package engine_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	secondWrite = `{"id":"second","kind":"tool","tool":"other","access":"write"}`
	secondPath  = "second"
	idKey       = "id"
	recipient   = "recipient"
	largeAmount = 99999.0
)

func fortyOrder() map[string]any {
	return map[string]any{totalKey: 40.0}
}

func mapValue(input any) func(wire.MapRequest) (wire.MapResponse, error) {
	return func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: input}, nil
	}
}

// askRoute is one plan taking one route: a false that used to send and now asks.
type askRoute struct {
	name   string
	steps  []string
	script func(b *bench)
	write  string
	words  []string
}

type routeExit struct {
	name string
	act  func(b *bench)
}

func routeExits() []routeExit {
	return []routeExit{
		{"a decline", func(b *bench) {
			b.answer(pendingApproval(b).ID, store.Answer{By: approverName, Decision: store.ApprovalDeclined})
		}},
		{"an expiry", func(b *bench) {
			pass(twoDays + 1)
			b.sweep()
		}},
	}
}

// expectAskThenNothing shows the new approval.requested from the stream, then each exit with no execute on the write.
func expectAskThenNothing(t *testing.T, route askRoute) {
	t.Helper()
	for _, exit := range routeExits() {
		t.Run(route.name+", then "+exit.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				t := b.t
				route.script(b)
				runID := b.runToRest(planOf(t, route.steps...), nil)
				reason := reasonOnTheRequest(b, runID)
				for _, part := range route.words {
					if !strings.Contains(reason, part) {
						t.Errorf("got %q, want it to name %s", reason, part)
					}
				}
				expect(t, "skips", len(named(b.events(runID), events.NameApprovalSkipped)), 0)
				expect(t, "sends before the exit", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 0)
				exit.act(b)
				expect(t, "sends after the exit", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 0)
				expect(t, "run status", b.status(runID), store.RunStopped)
				b.expectValidStream(runID)
			})
		})
	}
}

// writeRoute takes a false on the order with this check, mapping the write to what is given.
func writeRoute(name, check string, order, sent map[string]any, words ...string) askRoute {
	return askRoute{
		name:  name,
		steps: []string{checkedOrder, checkedAsk(check), checkedWrite},
		script: func(b *bench) {
			falseFromTheWorker(b, order, sent)
		},
		write: refundPath,
		words: words,
	}
}

func amountOf(value any) map[string]any {
	return map[string]any{amountKey: value}
}

// expectSkipStands shows the route still skips and sends once when each value of the write is in the context.
func expectSkipStands(t *testing.T, route askRoute) {
	t.Helper()
	t.Run(route.name+", seen", func(t *testing.T) {
		inBubble(t, func(b *bench) {
			t := b.t
			route.script(b)
			runID := b.runToRest(planOf(t, route.steps...), nil)
			expect(t, "run status", b.status(runID), store.RunCompleted)
			expect(t, "requests", len(named(b.events(runID), events.NameApprovalRequested)), 0)
			expect(t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, route.write)), 1)
		})
	})
}

// expectRefused shows the new approval.refused from the stream, naming the parts, with no execute on the path.
func expectRefused(b *bench, runID, path string, words ...string) {
	b.t.Helper()
	found := named(b.events(runID), events.NameApprovalRefused)
	if len(found) != 1 {
		b.t.Fatalf("got %d approval.refused, want 1", len(found))
	}
	reason, _ := found[0].Value[reasonWord].(string)
	for _, part := range words {
		if !strings.Contains(reason, part) {
			b.t.Errorf("got %q, want it to name %s", reason, part)
		}
	}
	expect(b.t, "sends", len(b.stub.CallsTo(workertest.EndpointExecute, path)), 0)
	expect(b.t, "the run", b.status(runID), store.RunFailed)
	b.expectValidStream(runID)
}

const reasonWord = "reason"
