package mcp_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// startedAt and movedAt are when the desk's runs were created and last moved on.
const (
	startedAt = "2026-12-30T10:00:00Z"
	movedAt   = "2026-12-30T10:20:00Z"
	slowRun   = "run_slow"
)

func startTime() time.Time { return time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC) }

// desk is a front desk whose status cards the test sets: a probe reads the card, a wait reads it too, as the guard's
// Finish does once the wait cap passes.
type desk struct {
	cards  map[string]string
	now    time.Time
	probed int
	waited int
}

func (d *desk) backend() mcp.Backend {
	b := stub()
	b.Now = func() time.Time { return d.now }
	b.List = func(http.ResponseWriter, *http.Request) ([]mcp.Tool, bool) {
		return []mcp.Tool{{Name: "slow", InputSchema: json.RawMessage(`{"type":"object"}`)}}, true
	}
	b.Finish = func(r *http.Request, runID string) any {
		if mcp.Probing(r.Context()) {
			d.probed++
			if status, found := d.cards[runID]; found {
				return map[string]any{
					"runId": runID, "status": status, mcp.KeyCreatedAt: startedAt, mcp.KeyLastUpdatedAt: movedAt,
				}
			}
		} else if r.Header.Get("Prefer") != "" {
			d.waited++
		}
		status, found := d.cards[runID]
		if !found {
			return map[string]string{}
		}
		answer := map[string]any{"runId": runID, "status": status}
		if status == "completed" {
			answer["output"] = map[string]any{"answer": 42}
		}
		return answer
	}
	return b
}

func reply(t *testing.T, d *desk, method, params string) map[string]any {
	t.Helper()
	got := serve(t, d.backend(), `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)
	var decoded map[string]any
	if err := json.Unmarshal(got.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func result(t *testing.T, decoded map[string]any) map[string]any {
	t.Helper()
	found, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", decoded)
	}
	return found
}

func check(t *testing.T, holds bool, what string, got any) {
	t.Helper()
	if !holds {
		t.Fatalf("%s: got %v", what, got)
	}
}

func textOf(t *testing.T, d *desk, params string) string {
	t.Helper()
	content := result(t, reply(t, d, "tools/call", params))["content"].([]any)
	return content[0].(map[string]any)["text"].(string)
}

// @obligation AC-74
func TestTasksAndFallback(t *testing.T) {
	d := &desk{now: startTime(), cards: map[string]string{slowRun: store.RunRunning}}
	newer := result(t, reply(t, d, "initialize", `{"protocolVersion":"`+mcp.TasksVersion+`"}`))
	older := result(t, reply(t, d, "initialize", `{"protocolVersion":"2025-06-18"}`))
	check(t, newer["protocolVersion"] == mcp.TasksVersion && newer["capabilities"].(map[string]any)["tasks"] != nil,
		"the tasks client's initialize", newer)
	check(t, older["protocolVersion"] == mcp.ProtocolVersion && older["capabilities"].(map[string]any)["tasks"] == nil,
		"the older client's initialize", older)
	listed := result(t, reply(t, d, "tools/list", `{}`))["tools"].([]any)[0].(map[string]any)
	check(t, listed["execution"].(map[string]any)["taskSupport"] == "optional", "the tool offers tasks", listed)
	task := result(t, reply(t, d, "tools/call", `{"name":"slow","task":{"ttl":60000}}`))["task"].(map[string]any)
	check(t, task["taskId"] == slowRun && task["status"] == mcp.TaskWorking && d.probed == 1,
		"the task-augmented call reads the status card", task)
	got := result(t, reply(t, d, "tasks/get", `{"taskId":"run_slow"}`))
	check(t, got["status"] == mcp.TaskWorking, "tasks/get of a slow run", got)
	stillGoing := reply(t, d, "tasks/result", `{"taskId":"run_slow"}`)["error"].(map[string]any)
	check(t, stillGoing["data"].(map[string]any)["follow"] != nil && d.waited == 1, "tasks/result at the cap",
		stillGoing)
	text := textOf(t, d, `{"name":"slow"}`)
	check(t, strings.Contains(text, `"follow":{"status":"/api/runs/run_slow"`), "the older client's answer", text)
	d.cards[slowRun] = "completed"
	got = result(t, reply(t, d, "tasks/get", `{"taskId":"run_slow"}`))
	check(t, got["status"] == mcp.TaskCompleted, "tasks/get of a finished run", got)
	done := result(t, reply(t, d, "tasks/result", `{"taskId":"run_slow"}`))
	check(t, done["isError"] == false && strings.Contains(
		done["content"].([]any)[0].(map[string]any)["text"].(string), `"answer":42`), "tasks/result when done", done)
	text = textOf(t, d, `{"name":"slow"}`)
	check(t, !strings.Contains(text, "follow"), "a finished answer has no follow links", text)
}

func TestTaskStatusesAndRefusals(t *testing.T) {
	d := &desk{now: startTime(), cards: map[string]string{"run_a": "stopped", "run_b": "failed", "run_c": "skipped"}}
	wants := map[string]string{"run_a": mcp.TaskCancelled, "run_b": mcp.TaskFailed, "run_c": mcp.TaskFailed}
	for id, want := range wants {
		if got := result(t, reply(t, d, "tasks/get", `{"taskId":"`+id+`"}`)); got["status"] != want {
			t.Errorf("%s reads %v, want %s", id, got["status"], want)
		}
	}
	for _, method := range []string{"tasks/get", "tasks/result"} {
		if refused := reply(t, d, method, `{"taskId":"run_none"}`); refused["error"] == nil {
			t.Errorf("%s of an unknown task was answered %v", method, refused)
		}
	}
	refused := serve(t, stub(), `{"jsonrpc":"2.0","id":1,"method":"tasks/get","params":{"taskId":"x"}}`)
	if !strings.Contains(refused.Body.String(), "-32602") {
		t.Fatalf("a backend with no Finish answered %s", refused.Body.String())
	}
	odd := mcp.Backend{Start: stub().Start, Finish: func(*http.Request, string) any { return "not an answer" }}
	got := serve(t, odd, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x"}}`)
	if !strings.Contains(got.Body.String(), "not an answer") {
		t.Fatalf("an answer that is not an object was changed: %s", got.Body.String())
	}
}

// @obligation AC-22
// TestAC22ATaskKeepsItsTimesAndIsForgottenAtItsTTL proves a task's times are its run's, the same on every read, and
// that the ttl it advertises ends it: asked a millisecond before, it answers; at the ttl it is as unknown as one never made.
func TestAC22ATaskKeepsItsTimesAndIsForgottenAtItsTTL(t *testing.T) {
	d := &desk{now: startTime(), cards: map[string]string{slowRun: store.RunRunning}}
	started := result(t, reply(t, d, "tools/call", `{"name":"slow","task":{}}`))["task"].(map[string]any)
	check(t, started["createdAt"] == startedAt && started["ttl"] == float64(time.Hour.Milliseconds()),
		"the task as it starts", started)
	d.now = startTime().Add(time.Hour - time.Millisecond)
	got := result(t, reply(t, d, "tasks/get", `{"taskId":"run_slow"}`))
	check(t, got["createdAt"] == startedAt && got["lastUpdatedAt"] == movedAt, "the task a millisecond before its ttl", got)
	d.now = startTime().Add(time.Hour)
	for _, method := range []string{"tasks/get", "tasks/result"} {
		gone := reply(t, d, method, `{"taskId":"run_slow"}`)
		never := reply(t, d, method, `{"taskId":"run_none"}`)
		check(t, gone["error"] != nil && gone["error"].(map[string]any)["code"] == never["error"].(map[string]any)["code"],
			method+" at the ttl", gone)
	}
	check(t, d.cards[slowRun] == store.RunRunning, "the run", d.cards)
}
