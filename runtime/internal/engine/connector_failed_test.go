package engine_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const outcomeFailed = "failed"

func expectFailed(b *bench, runID, source string) {
	b.t.Helper()
	found := connectorEvents(b, runID)
	if len(found) == 0 {
		b.t.Fatalf("a call that was tried must leave its event, got none")
	}
	for _, value := range found {
		expectNamed(b.t, value, createIssue, plan.AccessWrite, outcomeFailed)
		expect(b.t, hashKey, value[hashKey], any(createHash))
		if value["reason"] != nil {
			b.t.Fatalf("a failed call carries no words of the failure, got %+v", value)
		}
		if source == "" && value[sourceKey] != nil || source != "" && value[sourceKey] != any(source) {
			b.t.Fatalf("got source %v, want %q", value[sourceKey], source)
		}
	}
	b.expectValidStream(runID)
}

func TestAc34ALiveWriteThatParksAsUnknownLeavesItsEventAsFailed(t *testing.T) {
	inBubble(t, func(b *bench) {
		calls := &calling{err: errors.New("connection tracker: the server gave no answer in time: the limit is 30s")}
		runID := liveCreate(b, calls)
		expect(t, "status", b.status(runID), store.RunParked)
		expect(t, "events", len(connectorEvents(b, runID)), 1)
		expectFailed(b, runID, "live")
	})
}

func TestAc34ALiveCallTheServerAnswersWithAnErrorLeavesItsEventWithoutTheServersWords(t *testing.T) {
	inBubble(t, func(b *bench) {
		words := "connection tracker: the server answered tool create_issue with an error: read only today"
		runID := liveCreate(b, &calling{err: &connector.Failure{Message: words, Untrusted: true}})
		expect(t, "status", b.status(runID), store.RunFailed)
		expectFailed(b, runID, "live")
		if strings.Contains(asText(t, connectorEvents(b, runID)), "read only today") {
			t.Fatalf("the server's words are on the connector event")
		}
	})
}

func TestAc34ACallOnFakesThatFailsLeavesItsEventWithNoSource(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		script := titled("x")
		script.Execute = func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{}, errors.New("no answer is recorded for tracker/create-issue")
		}
		b.stub.On(createPath, script)
		step := connectorStep(createIssue, trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		if b.status(runID) == store.RunCompleted {
			t.Fatalf("a call with no answer cannot complete the run")
		}
		expectFailed(b, runID, "")
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)) > 0, true)
	})
}

func TestAc34ACallTheLiveGuardRefusesLeavesOneEventAndItIsTheRefusal(t *testing.T) {
	inBubble(t, func(b *bench) {
		runID := liveCreate(b, nil)
		found := connectorEvents(b, runID)
		expect(t, "events", len(found), 1)
		expectNamed(t, found[0], createIssue, plan.AccessWrite, "refused")
	})
}
