package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/entrywait"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/mcp"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/stream/streamtest"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// callerSite routes the waited agent over http and MCP, its one step held until the test releases it, on a
// hand-moved clock, so a slow run is called through every caller mode.
type callerSite struct {
	*site
	clock   *streamtest.Clock
	key     string
	release chan struct{}
}

func newCallerSite(t *testing.T) *callerSite {
	t.Helper()
	folder := t.TempDir()
	routes, keyPath := filepath.Join(folder, "entries.json"), filepath.Join(folder, "keys.json")
	c := &callerSite{
		clock: streamtest.NewClock(time.UnixMilli(1793714400000)), key: freshKey(),
		release: make(chan struct{}),
	}
	line := `{"name":"caller","hash":"` + keys.Hash(c.key) + `","permissions":["waited:run"]}`
	if os.WriteFile(routes, []byte(waitedRoutes), 0o600) != nil ||
		os.WriteFile(keyPath, []byte(`{"keys":[`+line+`]}`), 0o600) != nil {
		t.Fatal("writing the fixtures")
	}
	source := entries.NewSource(routes)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	c.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock = source, c.clock
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	c.files["waited.json"] = &fstest.MapFile{Data: []byte(waitedPlan)}
	c.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	c.stub.On("", workertestOutput(map[string]any{answerField: 42.0}))
	c.stub.On("a", workertest.Script{Execute: func(ctx context.Context, _ wire.ExecuteRequest) (
		wire.ExecuteResponse, error,
	) {
		select {
		case <-c.release:
		case <-ctx.Done():
		}
		return wire.ExecuteResponse{Output: map[string]any{answerField: 42.0}}, nil
	}})
	return c
}

func (c *callerSite) open(method, path, prefer, body string) *http.Response {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c.t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+c.key)
	if prefer != "" {
		req.Header.Set("Prefer", prefer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { closeBody(resp) })
	return resp
}

func (c *callerSite) send(method, path, prefer, body string) answer {
	c.t.Helper()
	resp := c.open(method, path, prefer, body) //nolint:bodyclose // closed by the test's cleanup
	data, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

// started is the answer of a run started over POST /api/runs.
type started struct {
	RunID  string           `json:"runId"`
	Status string           `json:"status"`
	Output map[string]any   `json:"output"`
	Follow *entrywait.Links `json:"follow"`
}

func decoded[T any](t *testing.T, body string) T {
	t.Helper()
	var into T
	if err := json.Unmarshal([]byte(body), &into); err != nil {
		t.Fatalf("decoding %s: %v", body, err)
	}
	return into
}

const (
	runBody     = `{"agent":"waited","input":{}}`
	answerField = "answer"
	nameField   = "name"
	taskField   = "taskId"
)

// waitPastTheCap starts a run asking to wait 90 s and moves the clock to the 25 s cap, one second short first, and
// gives the answer.
func (c *callerSite) waitPastTheCap(t *testing.T) answer {
	t.Helper()
	before := c.clock.Sleeping()
	answered := make(chan answer, 1)
	go func() { answered <- c.send(http.MethodPost, "/api/runs", "wait=90", runBody) }()
	streamtest.Within(t, "the wait asleep", func() bool { return c.clock.Sleeping() > before })
	c.clock.Advance(entrywait.DefaultCap - time.Second)
	select {
	case got := <-answered:
		t.Fatalf("the wait answered before its 25 s cap: %d %s", got.status, got.body)
	default:
	}
	c.clock.Advance(time.Second)
	select {
	case got := <-answered:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("the wait did not answer at its 25 s cap")
	}
	return answer{}
}

// @obligation AC-70
func TestAcceptedCarriesFollowLinks(t *testing.T) {
	c := newCallerSite(t)
	got := c.waitPastTheCap(t)
	answer := decoded[started](t, got.body)
	if got.status != http.StatusAccepted || answer.RunID == "" || answer.Follow == nil ||
		answer.Follow.Status != "/api/runs/"+answer.RunID || answer.Follow.Events != "/api/runs/"+answer.RunID+"/events" {
		t.Fatalf("past the cap the caller got %d %s", got.status, got.body)
	}
}

func (c *callerSite) mcp(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	got := c.send(http.MethodPost, "/mcp", "", string(body))
	if got.status != http.StatusOK {
		t.Fatalf("%s answered %d %s", method, got.status, got.body)
	}
	return decoded[map[string]any](t, got.body)
}

func resultOf(t *testing.T, reply map[string]any) map[string]any {
	t.Helper()
	result, ok := reply["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", reply)
	}
	return result
}

// mcpTask starts the waited tool as a task and gives its task, as a client on the version with tasks does.
func (c *callerSite) mcpTask(t *testing.T) map[string]any {
	t.Helper()
	hello := resultOf(t, c.mcp(t, "initialize", map[string]any{"protocolVersion": mcp.TasksVersion}))
	if hello["protocolVersion"] != mcp.TasksVersion || hello["capabilities"].(map[string]any)["tasks"] == nil {
		t.Fatalf("a tasks client was answered %v", hello)
	}
	call := c.mcp(t, "tools/call", map[string]any{
		"name": "waited", "arguments": map[string]any{},
		"task": map[string]any{"ttl": 60000},
	})
	task, _ := resultOf(t, call)["task"].(map[string]any)
	if task == nil || task[taskField] == "" {
		t.Fatalf("the task-augmented call gave %v", call)
	}
	return task
}

// streamed opens the follow link's event stream and gives what it shows.
func (c *callerSite) streamed(follow *entrywait.Links) *streamtest.Collector {
	resp := c.open(http.MethodGet, follow.Events, "", "") //nolint:bodyclose // closed by the test's cleanup
	collector := &streamtest.Collector{}
	go readSSE(resp.Body, collector)
	return collector
}

// @obligation AC-71
func TestNoCallerTimesOutSilently(t *testing.T) {
	c := newCallerSite(t)
	waited := c.waitPastTheCap(t)
	follow := decoded[started](t, waited.body).Follow
	if waited.status != http.StatusAccepted || follow == nil {
		t.Fatalf("the waiting caller got %d %s", waited.status, waited.body)
	}
	accepted := c.send(http.MethodPost, "/api/runs", "", runBody)
	if decoded[started](t, accepted.body).Follow == nil || accepted.status != http.StatusAccepted {
		t.Fatalf("the accepted caller got %d %s", accepted.status, accepted.body)
	}
	long := c.streamed(follow)
	streamtest.Within(t, "a stream event", func() bool { return len(long.Seen()) > 0 })
	for range 5 {
		streamtest.Within(t, "the heartbeat asleep", func() bool { return c.clock.Sleeping() > 0 })
		c.clock.Advance(time.Minute)
	}
	streamtest.Within(t, "a heartbeat before the 10 minute idle limit", func() bool { return long.Beats() > 0 })
	c.expectMCPFollows(t)
	if !long.Open() {
		t.Fatal("the long answer stream closed while its run went on")
	}
}

// expectMCPFollows calls the slow tool as a task and as an older client, and expects each to end on a status or a
// follow link before the wait cap.
func (c *callerSite) expectMCPFollows(t *testing.T) {
	t.Helper()
	task := c.mcpTask(t)
	if task["status"] != mcp.TaskWorking {
		t.Fatalf("the slow task reads %v", task)
	}
	status := resultOf(t, c.mcp(t, "tasks/get", map[string]any{taskField: task[taskField]}))
	if status["status"] != mcp.TaskWorking || status["pollInterval"] == nil {
		t.Fatalf("tasks/get gave %v", status)
	}
	before := c.clock.Sleeping()
	replied := make(chan map[string]any, 1)
	go func() { replied <- c.mcp(t, "tasks/result", map[string]any{taskField: task[taskField]}) }()
	streamtest.Within(t, "tasks/result waiting", func() bool { return c.clock.Sleeping() > before })
	c.clock.Advance(entrywait.DefaultCap)
	failure, _ := (<-replied)["error"].(map[string]any)
	if failure == nil || failure["data"].(map[string]any)["follow"] == nil {
		t.Fatalf("tasks/result past the cap gave no follow: %v", failure)
	}
	old := c.mcp(t, "tools/call", map[string]any{nameField: "waited", "arguments": map[string]any{}})
	text := resultOf(t, old)["content"].([]any)[0].(map[string]any)["text"].(string)
	if decoded[started](t, text).Follow == nil {
		t.Fatalf("a client with no tasks got %s", text)
	}
}

// @obligation AC-82
func TestEveryModeEndsOnAVisibleOutcome(t *testing.T) {
	c := newCallerSite(t)
	task := c.mcpTask(t)
	accepted := decoded[started](t, c.send(http.MethodPost, "/api/runs", "", runBody).body)
	long := c.streamed(accepted.Follow)
	before := c.clock.Sleeping()
	answered := make(chan answer, 1)
	go func() { answered <- c.send(http.MethodPost, "/api/runs", "wait=20", runBody) }()
	streamtest.Within(t, "the wait asleep", func() bool { return c.clock.Sleeping() > before })
	close(c.release)
	got := <-answered
	if finished := decoded[started](t, got.body); got.status != http.StatusOK || finished.Status != "completed" ||
		finished.Output[answerField] != 42.0 || finished.Follow != nil {
		t.Fatalf("the waiting caller got %d %s", got.status, got.body)
	}
	c.engine.Wait()
	c.expectFinishedEverywhere(t, task, long)
}

// expectFinishedEverywhere expects the stream, the task status and the task result of a finished run to show it.
func (c *callerSite) expectFinishedEverywhere(t *testing.T, task map[string]any, long *streamtest.Collector) {
	t.Helper()
	streamtest.Within(t, "the stream ends on the finished run", func() bool { return !long.Open() })
	if seen := long.Seen(); len(seen) == 0 || seen[len(seen)-1].Type != "RUN_FINISHED" {
		t.Fatalf("the long answer stream ended on %v", seen)
	}
	if status := resultOf(t, c.mcp(t, "tasks/get", map[string]any{taskField: task[taskField]})); status["status"] !=
		mcp.TaskCompleted {
		t.Fatalf("the finished task reads %v", status)
	}
	result := resultOf(t, c.mcp(t, "tasks/result", map[string]any{taskField: task[taskField]}))
	if result["isError"] != false || result["_meta"] == nil {
		t.Fatalf("tasks/result gave %v", result)
	}
	stranger := c.mcp(t, "tasks/get", map[string]any{"taskId": "run_not_yours"})
	if stranger["error"] == nil {
		t.Fatalf("a task that is not the caller's was read: %v", stranger)
	}
}
