package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	trackerName   = "tracker"
	createIssue   = "tracker/create-issue"
	searchIssues  = "tracker/search-issues"
	createPath    = "create"
	trackerGrants = `["tracker:read","tracker:write"]`
	titleSchema   = `{"type":"object","required":["title"],"additionalProperties":false,` +
		`"properties":{"title":{"type":"string"}}}`
	issueSchema = `{"type":"object","required":["id"],"additionalProperties":false,"properties":{"id":{"type":"string"}}}`
)

func connectorStep(tool, connection, access string) string {
	return `{"id":"create","kind":"tool","tool":"` + tool + `","access":"` + access + `","connection":"` +
		connection + `","hosts":["mcp.tracker.example"]}`
}

func trackerConnections() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		trackerName: {
			Driver: connections.DriverMCP, Hosts: []string{"mcp.tracker.example"},
			Settings: map[string]any{"url": "https://mcp.tracker.example/mcp"},
		},
		"desk": {Driver: "openapi", Hosts: []string{"mcp.tracker.example"}},
	}}
}

func trackerTools() *connections.Tools {
	object := json.RawMessage(`{"type":"object"}`)
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		createIssue: {
			Connection: trackerName, Source: connections.SourceMCP, Access: plan.AccessWrite, Name: "create_issue",
			Input: json.RawMessage(titleSchema), Output: json.RawMessage(issueSchema), Hash: "sha256:create",
		},
		searchIssues: {
			Connection: trackerName, Source: connections.SourceMCP, Access: "read", Name: "search_issues",
			Input: object, Output: object, Hash: "sha256:search",
		},
	}}
}

func titled(title any) workertest.Script {
	return workertest.Script{Map: mapTo(map[string]any{"title": title})}
}

type refusedTool struct {
	name, grants, step string
	title              any
	refusal            string
}

func refusedTools() []refusedTool {
	return []refusedTool{
		{
			"a tool that is not among the compiled tools", trackerGrants,
			connectorStep("tracker/delete-issue", trackerName, plan.AccessWrite), "x",
			"tool tracker/delete-issue is not among the compiled tools of connection tracker",
		},
		{
			"a connection the plan does not grant", `["shop:read"]`,
			connectorStep(createIssue, trackerName, plan.AccessWrite), "x",
			"runs tool tracker/create-issue on connection tracker with write access, which agent.yaml does not grant",
		},
		{
			"granted read while the tool is a write", `["tracker:read"]`,
			connectorStep(createIssue, trackerName, "read"), "x",
			"the plan runs tool tracker/create-issue as a read, and the build compiled it as a write",
		},
		{
			"an input its schema refuses", trackerGrants, connectorStep(createIssue, trackerName, plan.AccessWrite), 7,
			"tool tracker/create-issue was given an input its schema refuses: /title",
		},
	}
}

// @obligation AC-20
func TestAc20TheLiveGuardRefusesAConnectorToolBeforeAnythingLeaves(t *testing.T) {
	for _, tc := range refusedTools() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				onConnectorEngine(b, engine.ModeLive)
				b.stub.On(createPath, titled(tc.title))
				runID := b.runToRest(decodePlan(t, grantedPlan(tc.grants, tc.step)), map[string]any{})
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 0)
				finished := typed(b.events(runID), events.TypeStepFinished)
				if len(finished) != 1 || !strings.Contains(finished[0].Error, tc.refusal) {
					t.Fatalf("want a refusal naming %q, got %+v", tc.refusal, finished)
				}
				b.expectValidStream(runID)
			})
		})
	}
}

func TestOnFakesAConnectorToolIsAnsweredByTheWorkerAndTheTableIsNotAsked(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes)
		script := titled("x")
		script.Execute = outputs(map[string]any{"id": "T-1"}).Execute
		b.stub.On(createPath, script)
		step := connectorStep("tracker/delete-issue", trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 1)
	})
}

func onConnectorEngine(b *bench, mode string) {
	b.engine.Close()
	b.engine = engine.New(engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: mode, IDs: b.ids, Connections: trackerConnections(),
		Tools: trackerTools(), Logger: discardLogger(),
	})
}
