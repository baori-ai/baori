package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func liveCreate(b *bench, calls *calling) string {
	b.t.Helper()
	onConnectorEngine(b, engine.ModeLive, calls)
	b.stub.On(createPath, titled("Printer on fire"))
	step := connectorStep(createIssue, trackerName, plan.AccessWrite)
	return b.runToRest(decodePlan(b.t, grantedPlan(trackerGrants, step)), map[string]any{})
}

func TestInLiveModeTheGuardCallsAnMcpToolItselfAndNeverAsksTheWorker(t *testing.T) {
	inBubble(t, func(b *bench) {
		calls := &calling{output: map[string]any{"id": "T-1"}}
		runID := liveCreate(b, calls)
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 0)
		seen := calls.seen()
		if len(seen) != 1 || seen[0].Name != "create_issue" || seen[0].Connection != trackerName {
			t.Fatalf("the guard must call the pinned name once, got %+v", seen)
		}
		expect(t, "input", asText(t, calls.inputs[0]), `{"title":"Printer on fire"}`)
		expect(t, "output", asText(t, b.stepResult(runID, createPath).Output), `{"id":"T-1"}`)
		expect(t, "write.sent", len(named(b.events(runID), events.NameWriteSent)), 1)
		b.expectValidStream(runID)
	})
}

// @obligation AC-32
func TestAc32ALiveWriteWithNoUsableAnswerParksAsUnknownAndIsSentOnce(t *testing.T) {
	inBubble(t, func(b *bench) {
		calls := &calling{err: errors.New("connection tracker: the server gave no answer in time: the limit is 30s")}
		runID := liveCreate(b, calls)
		expect(t, "status", b.status(runID), store.RunParked)
		expect(t, "calls of the server", len(calls.seen()), 1)
		unresolved, err := b.store.Unresolved(runID)
		if err != nil || len(unresolved) != 1 || unresolved[0].Status != store.OpUnknown {
			t.Errorf("got %+v, %v, want one unknown operation", unresolved, err)
		}
		b.expectValidStream(runID)
	})
}

// @obligation AC-33
func TestAc33AStatedFailureOfTheServerFailsTheStepAndMarksItsTextUntrusted(t *testing.T) {
	inBubble(t, func(b *bench) {
		words := "connection tracker: the server answered tool create_issue with an error, in its own words, " +
			"which are not trusted: read only today"
		runID := liveCreate(b, &calling{err: &connector.Failure{Message: words, Untrusted: true}})
		expect(t, "status", b.status(runID), store.RunFailed)
		finished := typed(b.events(runID), events.TypeStepFinished)
		if len(finished) != 1 || finished[0].Error != words || !finished[0].Untrusted {
			t.Fatalf("the failure must carry the sentence, marked untrusted, got %+v", finished)
		}
		unresolved, err := b.store.Unresolved(runID)
		if err != nil || len(unresolved) != 0 {
			t.Errorf("a stated failure leaves no unknown write, got %+v, %v", unresolved, err)
		}
	})
}

// @obligation AC-31
func TestAc31ADriftedServerFailsTheStepWithTheSentenceToBuildAgain(t *testing.T) {
	inBubble(t, func(b *bench) {
		words := "connection tracker: the server no longer takes this call as pinned: it answered with the error " +
			"code -32602. Run baori build again"
		runID := liveCreate(b, &calling{err: &connector.Failure{Message: words}})
		expect(t, "status", b.status(runID), store.RunFailed)
		finished := typed(b.events(runID), events.TypeStepFinished)
		if len(finished) != 1 || !strings.HasSuffix(finished[0].Error, "Run baori build again") || finished[0].Untrusted {
			t.Fatalf("the failure must tell the developer to build again, got %+v", finished)
		}
	})
}

func TestALiveReadOfAnMcpToolIsCalledByTheGuardAndFailsWhenNoAnswerComes(t *testing.T) {
	inBubble(t, func(b *bench) {
		calls := &calling{err: errors.New("connection tracker: the server could not be reached")}
		onConnectorEngine(b, engine.ModeLive, calls)
		step := strings.Replace(connectorStep(searchIssues, trackerName, readAccess), `"create"`, `"search"`, 1)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "calls of the server", len(calls.seen()), 1)
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, "search")), 0)
	})
}

func TestALiveGuardWithNothingThatCallsRefusesTheTool(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := liveCreate(b, nil)
		expect(t, "status", b.status(runID), store.RunFailed)
		finished := typed(b.events(runID), events.TypeStepFinished)
		want := "tool tracker/create-issue has nothing in this guard that calls it"
		if len(finished) != 1 || !strings.Contains(finished[0].Error, want) {
			t.Fatalf("want a refusal naming %q, got %+v", want, finished)
		}
	})
}

// @obligation AC-41
func TestAc41ALiveGuardRefusesAnApiDescriptionToolAndAPackageToolWithNoCallAndNoKeyRead(t *testing.T) {
	cases := map[string]string{"desk/get-ticket": deskName, "payments/retrieve-customer": paymentsName}
	for tool, connection := range cases {
		t.Run(tool, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				calls := &calling{}
				onConnectorEngine(b, engine.ModeLive, calls)
				step := connectorStep(tool, connection, readAccess)
				runID := b.runToRest(decodePlan(t, grantedPlan(`["`+connection+`:read"]`, step)), map[string]any{})
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "calls of the server", len(calls.seen()), 0)
				expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 0)
				finished := typed(b.events(runID), events.TypeStepFinished)
				want := "live HTTP calls are not built yet: tool " + tool + " of connection " + connection
				if len(finished) != 1 || !strings.Contains(finished[0].Error, want) {
					t.Fatalf("want a refusal naming %q, got %+v", want, finished)
				}
			})
		})
	}
}
