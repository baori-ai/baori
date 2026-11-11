package engine_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	searchPath    = "search"
	sourceKey     = "source"
	outcomeKey    = "outcome"
	hashKey       = "hash"
	hiddenValue   = "marker-9f2c-never-shown"
	secretRemoved = "[secret removed]"
	tokenSchema   = `{"type":"object","properties":{"title":{"type":"string"},` +
		`"token":{"type":"string","dataClass":"secret"},` +
		`"people":{"type":"array","items":{"type":"object","properties":{"pin":{"type":"string","dataClass":"secret"}}}}}}`
)

func searchStep() string {
	return `{"id":"search","kind":"tool","tool":"tracker/search-issues","access":"read","connection":"tracker",` +
		`"hosts":["mcp.tracker.example"]}`
}

func sourced(source string) workertest.Script {
	return workertest.Script{
		Map: mapTo(map[string]any{}),
		Execute: func(context.Context, wire.ExecuteRequest) (wire.ExecuteResponse, error) {
			return wire.ExecuteResponse{Output: map[string]any{}, Source: source}, nil
		},
	}
}

func connectorEvents(b *bench, runID string) []map[string]any {
	b.t.Helper()
	found := []map[string]any{}
	for _, e := range named(b.events(runID), events.NameConnectorCalled) {
		var value map[string]any
		decodeRaw(b.t, []byte(asText(b.t, e.Value)), &value)
		found = append(found, value)
	}
	return found
}

func expectNamed(t *testing.T, value map[string]any, tool, access, outcome string) {
	t.Helper()
	expect(t, "connection", value["connection"], any(trackerName))
	expect(t, "tool", value["tool"], any(tool))
	expect(t, "access", value["access"], any(access))
	expect(t, outcomeKey, value[outcomeKey], any(outcome))
}

func TestAc34AConnectorToolThatRunsAndOneThatIsRefusedEachLeaveAnEvent(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		b.stub.On(searchPath, sourced("recorded"))
		b.stub.On(createPath, titled("x"))
		steps := searchStep() + "," + connectorStep(createIssue, trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(`["tracker:read"]`, steps)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunFailed)
		found := connectorEvents(b, runID)
		if len(found) != 2 {
			t.Fatalf("want one event for the tool that ran and one for the refused tool, got %+v", found)
		}
		expectNamed(t, found[0], searchIssues, readAccess, "executed")
		expect(t, hashKey, found[0][hashKey], any(searchHash))
		expect(t, sourceKey, found[0][sourceKey], any("recorded"))
		expectNamed(t, found[1], createIssue, plan.AccessWrite, "refused")
		expect(t, hashKey, found[1][hashKey], any(createHash))
		reason, _ := found[1]["reason"].(string)
		if !strings.Contains(reason, "which agent.yaml does not grant") || found[1][sourceKey] != nil {
			t.Fatalf("a refusal says why and names no answer, got %+v", found[1])
		}
		for _, e := range named(b.events(runID), events.NameConnectorCalled) {
			expect(t, "run", e.RunID, runID)
		}
		b.expectValidStream(runID)
	})
}

func TestAc34TheEventSaysWhetherTheAnswerWasRecordedSchemaDerivedOrLive(t *testing.T) {
	for _, source := range []string{"recorded", "example", "fake"} {
		inBubble(t, func(b *bench) {
			onConnectorEngine(b, engine.ModeFakes, nil)
			b.stub.On(searchPath, sourced(source))
			runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, searchStep())), map[string]any{})
			expect(t, sourceKey, connectorEvents(b, runID)[0][sourceKey], any(source))
			b.expectValidStream(runID)
		})
	}
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		b.stub.On(searchPath, sourced("the worker's own word"))
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, searchStep())), map[string]any{})
		if got := connectorEvents(b, runID)[0]; got[sourceKey] != nil {
			t.Fatalf("a source no worker may give is left out, got %+v", got)
		}
		b.expectValidStream(runID)
	})
	inBubble(t, func(b *bench) {
		runID := liveCreate(b, &calling{output: map[string]any{"id": "T-9"}})
		found := connectorEvents(b, runID)
		expect(t, "events", len(found), 1)
		expectNamed(t, found[0], createIssue, plan.AccessWrite, "executed")
		expect(t, sourceKey, found[0][sourceKey], any("live"))
		b.expectValidStream(runID)
	})
}

func TestAc34ALiveRefusalLeavesItsEventAndAToolTheProjectWroteLeavesNone(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeLive, &calling{})
		b.stub.On(createPath, titled("x"))
		step := connectorStep("tracker/delete-issue", trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		found := connectorEvents(b, runID)
		expect(t, "events", len(found), 1)
		expectNamed(t, found[0], "tracker/delete-issue", plan.AccessWrite, "refused")
		if found[0][hashKey] != nil {
			t.Fatalf("a tool the build never compiled has no hash, got %+v", found[0])
		}
		b.expectValidStream(runID)
	})
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		step := `{"id":"create","kind":"tool","tool":"issue-refund","access":"write","connection":"tracker"}`
		runID := b.runToRest(decodePlan(t, grantedPlan(`["shop:read"]`, step)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunFailed)
		expect(t, "events", len(connectorEvents(b, runID)), 0)
	})
}

func secretTools() *connections.Tools {
	tools := trackerTools()
	search := tools.Tools[searchIssues]
	search.Input = json.RawMessage(tokenSchema)
	tools.Tools[searchIssues] = search
	return tools
}

func TestAc34NoInputValueMarkedSecretIsInAnyEventOfTheRun(t *testing.T) {
	inBubble(t, func(b *bench) {
		b.engine.Close()
		b.engine = engine.New(engine.Options{
			Store: b.store, Worker: b.stub, Hub: b.hub, Mode: engine.ModeFakes, IDs: b.ids,
			Connections: trackerConnections(), Tools: secretTools(), Logger: discardLogger(),
		})
		script := sourced("example")
		script.Map = mapTo(map[string]any{
			"topic": "Printer", "token": hiddenValue, "extra": 1,
			"people": []any{map[string]any{"pin": hiddenValue, "who": "Sara"}},
		})
		b.stub.On(searchPath, script)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, searchStep())), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		stream := asText(t, b.events(runID))
		if strings.Contains(stream, hiddenValue) {
			t.Fatalf("a value marked secret is in the event stream: %s", stream)
		}
		started := typed(b.events(runID), events.TypeStepStarted)
		shown := asText(t, started[len(started)-1].Input)
		want := `{"extra":1,"people":[{"pin":"` + secretRemoved + `","who":"Sara"}],"token":"` + secretRemoved +
			`","topic":"Printer"}`
		expect(t, "input shown", shown, want)
		calls := b.stub.CallsTo(workertest.EndpointExecute, searchPath)
		expect(t, "worker executes", len(calls), 1)
	})
}

func TestAc58TheGuardTakesReadOrWriteFromThePlanWhateverTheWorkerAnswers(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		script := sourced("recorded")
		script.Map = titled("x").Map
		b.stub.On(createPath, script)
		step := connectorStep(createIssue, trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "write.sent", len(named(b.events(runID), events.NameWriteSent)), 1)
		expectNamed(t, connectorEvents(b, runID)[0], createIssue, plan.AccessWrite, "executed")
	})
}
