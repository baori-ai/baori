package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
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
	deskName      = "desk"
	paymentsName  = "payments"
	trackerHost   = "mcp.tracker.example"
	readAccess    = "read"
	createIssue   = "tracker/create-issue"
	searchIssues  = "tracker/search-issues"
	createPath    = "create"
	trackerGrants = `["tracker:read","tracker:write"]`
	createHash    = "sha256:1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f809"
	searchHash    = "sha256:5f1f2f0a7b0f6d1c3c7a9d4b8e2a6c0d4f8b2e6a0c4d8f2b6e0a4c8d2f6b0e4a"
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
			Driver: connections.DriverMCP, Hosts: []string{trackerHost},
			Settings: map[string]any{"url": "https://mcp.tracker.example/mcp"},
		},
		deskName:     {Driver: "openapi", Hosts: []string{trackerHost}},
		paymentsName: {Driver: paymentsName, Hosts: []string{trackerHost}},
	}}
}

func trackerTools() *connections.Tools {
	object := json.RawMessage(`{"type":"object"}`)
	return &connections.Tools{Format: connections.ToolsFormat, Tools: map[string]connections.Tool{
		createIssue: {
			Connection: trackerName, Source: connections.SourceMCP, Access: plan.AccessWrite, Name: "create_issue",
			Input: json.RawMessage(titleSchema), Output: json.RawMessage(issueSchema), Hash: createHash,
		},
		"desk/get-ticket": {Connection: deskName, Source: connections.SourceOpenAPI, Access: readAccess, Input: object},
		"payments/retrieve-customer": {
			Connection: paymentsName, Source: connections.SourcePackage, Access: readAccess, Input: object,
		},
		searchIssues: {
			Connection: trackerName, Source: connections.SourceMCP, Access: readAccess, Name: "search_issues",
			Input: object, Output: object, Hash: searchHash,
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
			"an input its schema refuses", trackerGrants, connectorStep(createIssue, trackerName, plan.AccessWrite), 7,
			"tool tracker/create-issue was given an input its schema refuses: /title",
		},
	}
}

func TestAc20TheLiveGuardRefusesAConnectorToolBeforeAnythingLeaves(t *testing.T) {
	for _, tc := range refusedTools() {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, func(b *bench) {
				calls := &calling{}
				onConnectorEngine(b, engine.ModeLive, calls)
				b.stub.On(createPath, titled(tc.title))
				runID := b.runToRest(decodePlan(t, grantedPlan(tc.grants, tc.step)), map[string]any{})
				expect(t, "status", b.status(runID), store.RunFailed)
				expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 0)
				expect(t, "calls of the server", len(calls.seen()), 0)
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
		calls := &calling{}
		onConnectorEngine(b, engine.ModeFakes, calls)
		script := titled("x")
		script.Execute = outputs(map[string]any{"id": "T-1"}).Execute
		b.stub.On(createPath, script)
		step := connectorStep("tracker/delete-issue", trackerName, plan.AccessWrite)
		runID := b.runToRest(decodePlan(t, grantedPlan(trackerGrants, step)), map[string]any{})
		expect(t, "status", b.status(runID), store.RunCompleted)
		expect(t, "worker executes", len(b.stub.CallsTo(workertest.EndpointExecute, createPath)), 1)
		expect(t, "calls of the server", len(calls.seen()), 0)
	})
}

// calling stands in for the guard's own caller: it keeps each call and answers as the test says.
type calling struct {
	mu     sync.Mutex
	calls  []connections.Tool
	inputs []any
	output any
	err    error
}

func (c *calling) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, tool)
	c.inputs = append(c.inputs, input)
	return c.output, c.err
}

func (c *calling) seen() []connections.Tool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

func onConnectorEngine(b *bench, mode string, calls *calling) {
	b.engine.Close()
	options := engine.Options{
		Store: b.store, Worker: b.stub, Hub: b.hub, Mode: mode, IDs: b.ids, Connections: trackerConnections(),
		Tools: trackerTools(), Logger: discardLogger(),
	}
	if calls != nil {
		options.Connector = calls
	}
	b.engine = engine.New(options)
}

// TD-01M6ZFH7QS, AC-13: before the fix nothing at load held a read step to its pinned access.
func TestAC13InLiveModeAToolPinnedAsAWriteAndPlannedAsAReadIsRefusedAndNothingIsSent(t *testing.T) {
	inBubble(t, func(b *bench) {
		calls := &calling{}
		onConnectorEngine(b, engine.ModeLive, calls)
		b.stub.On(createPath, titled("x"))
		ask := strings.Replace(plainBind, `"binds"`, `"condition":{"reads":["input"]},"binds"`, 1)
		steps := ask + `,` + loneWrite + `,` + connectorStep(createIssue, trackerName, readAccess)
		_, err := b.engine.Start(engine.StartRequest{Plan: decodePlan(b.t, grantedPlan(trackerGrants, steps))})
		b.engine.Wait()
		if !errors.Is(err, engine.ErrRefused) || !strings.Contains(err.Error(), "tools.json pins it as a write") {
			b.t.Errorf("got %v, want the plan refused at load", err)
		}
		expect(b.t, "worker calls", len(b.stub.Calls()), 0)
		expect(b.t, "calls of the server", len(calls.seen()), 0)
	})
}

func TestOnFakesAReadPinnedAsAWriteIsLeftToTheWorker(t *testing.T) {
	inBubble(t, func(b *bench) {
		onConnectorEngine(b, engine.ModeFakes, nil)
		step := connectorStep(createIssue, trackerName, readAccess)
		if err := b.engine.Check(decodePlan(b.t, grantedPlan(trackerGrants, step))); err != nil {
			b.t.Errorf("got %v, want the fakes route to load", err)
		}
	})
}
