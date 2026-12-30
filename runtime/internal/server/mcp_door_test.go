package server_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
)

const (
	mcpPath  = "/mcp"
	listTool = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
)

func callTool(input string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"refund","arguments":` + input + `}}`
}

func TestAC4MCPListsExactlyTheAgentsRoutedMCPThatTheKeyMayRun(t *testing.T) {
	s, _, _ := routedSite(t)
	for _, key := range []string{s.keys.desk, keys.DevKey, s.keys.ops} {
		got := s.call(mcpPath, key, listTool)
		listed := strings.Count(got.body, `"name":`) == 1 && strings.Contains(got.body, `"name":"refund"`)
		if got.status != http.StatusOK || !listed {
			t.Errorf("got %d %s, want refund alone", got.status, got.body)
		}
	}
	if got := s.call(mcpPath, s.keys.other, listTool); strings.Contains(got.body, agentName) {
		t.Errorf("a key that may not run refund saw it: %s", got.body)
	}
	if got := s.call(mcpPath, "", listTool); !strings.Contains(got.body, `"tools":[]`) {
		t.Errorf("no key from this machine saw a keyed tool: %s", got.body)
	}
}

func TestAC19MCPRefusesAWrongKeyWithTheHTTPSentenceAndChecksTheCall(t *testing.T) {
	s, _, _ := routedSite(t)
	overMCP := s.call(mcpPath, "not-a-key", listTool)
	overHTTP := s.call("/support/refunds", "not-a-key", ticketInput())
	if overMCP.status != http.StatusUnauthorized || overMCP.body != overHTTP.body {
		t.Errorf("got %d %q, want the http 401 %q", overMCP.status, overMCP.body, overHTTP.body)
	}
	expect(t, "a call by a key that may not", s.call(mcpPath, s.keys.other, callTool(ticketInput())).status,
		http.StatusForbidden)
	started := s.call(mcpPath, s.keys.desk, callTool(ticketInput()))
	if started.status != http.StatusOK || !strings.Contains(started.body, `runId`) {
		t.Errorf("got %d %s, want the run id", started.status, started.body)
	}
	unknown := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"fraud-check","arguments":{}}}`
	unrouted := s.call(mcpPath, s.keys.desk, unknown)
	forbidden := s.call(mcpPath, s.keys.other, callTool(ticketInput()))
	if unrouted.status != http.StatusForbidden || unrouted.body != forbidden.body {
		t.Errorf("got %d %q, want the refusal %q", unrouted.status, unrouted.body, forbidden.body)
	}
	expect(t, "an unrouted tool with no key", s.call(mcpPath, "", unknown).status, http.StatusUnauthorized)
	expect(t, "a call with no key", s.call(mcpPath, "", callTool("{}")).status, http.StatusUnauthorized)
}

func TestFR57NoKeyFromThisMachineListsOnlyPublicMCPRoutes(t *testing.T) {
	s, source, _ := routedSite(t)
	s.files["other.json"] = &fstest.MapFile{Data: []byte(otherPlan)}
	s.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	table := *source.Table()
	table.Routes = append(table.Routes,
		publicTool(otherAgent),
		publicTool("nobody"))
	source.Set(&table)
	got := s.call(mcpPath, "", listTool)
	listed := strings.Contains(got.body, `"name":"other","inputSchema":{"type":"object"}`)
	if !listed || strings.Contains(got.body, agentName) {
		t.Errorf("got %s, want the public tool alone", got.body)
	}
}

func publicTool(agent string) entries.Route {
	return entries.Route{
		Kind: entries.KindMCP, Address: mcpPath, Agent: agent, Auth: entries.Auth{Kind: entries.AuthNone}, Public: true,
	}
}

func TestABadInputOverHTTPOrMCPStartsNoRun(t *testing.T) {
	s, _, _ := routedSite(t)
	expect(t, "http input outside the schema", s.call("/support/refunds", s.keys.desk, "{}").status, http.StatusBadRequest)
	expect(t, "http body not JSON", s.call("/support/refunds", s.keys.desk, "{").status, http.StatusBadRequest)
	expect(t, "mcp input outside the schema", s.call(mcpPath, s.keys.desk, callTool("{}")).status, http.StatusBadRequest)
}

// @obligation AC-21
// TestAC21ASlowRunIsFollowedByPollingAloneToItsOutput proves the polling half of acceptance test 15: a client calls a
// run longer than the 25 second wait cap as a task, then only polls tasks/get until it reads completed, and
// tasks/result gives the run's output. The times it reads are the run's, the same on each poll.
func TestAC21ASlowRunIsFollowedByPollingAloneToItsOutput(t *testing.T) {
	c := newCallerSite(t)
	task := c.mcpTask(t)
	asked := map[string]any{taskField: task[taskField]}
	poll := func() map[string]any { return resultOf(t, c.mcp(t, "tasks/get", asked)) }
	for range 4 {
		c.clock.Advance(10 * time.Second)
		if got := poll(); got["status"] != mcp.TaskWorking || got["createdAt"] != task["createdAt"] {
			t.Fatalf("a run past the wait cap reads %v, want working since %v", got, task["createdAt"])
		}
	}
	close(c.release)
	streamtest.Within(t, "the task completed", func() bool { return poll()["status"] == mcp.TaskCompleted })
	done := resultOf(t, c.mcp(t, "tasks/result", asked))
	text := done["content"].([]any)[0].(map[string]any)["text"].(string)
	if done["isError"] != false || decoded[started](t, text).Output[answerField] != 42.0 {
		t.Fatalf("tasks/result gave %v", done)
	}
}

// @obligation AC-22
// TestAC22AnOutlivedTaskLeavesItsRunUntouched proves the guard forgets a task at its ttl while its run goes on and is
// still read on the run API.
func TestAC22AnOutlivedTaskLeavesItsRunUntouched(t *testing.T) {
	c := newCallerSite(t)
	asked := map[string]any{taskField: c.mcpTask(t)[taskField]}
	c.clock.Advance(time.Hour)
	if refused := c.mcp(t, "tasks/get", asked)["error"]; refused == nil {
		t.Fatal("a task at its ttl was answered")
	}
	got := c.send(http.MethodGet, "/api/runs/"+asked[taskField].(string), "", "")
	if got.status != http.StatusOK || !strings.Contains(got.body, `"status":"running"`) {
		t.Fatalf("the run of an outlived task reads %d %s", got.status, got.body)
	}
}
