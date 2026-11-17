package server_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	waitedPlan = `{"plan":1,"agent":"waited","version":"1.0.0","output":{"type":"object"},` +
		`"steps":[{"id":"a","kind":"code"}]}`
	waitedRoute  = `"agent":"waited","file":"entries/w.ts","auth":{"kind":"api-key"},"public":false}`
	waitedRoutes = `{"entries":1,"routes":[{"kind":"http","address":"/w/waited",` + waitedRoute +
		`,{"kind":"mcp","address":"/mcp",` + waitedRoute + `]}`
	waitedPath = "/w/waited"
)

// waitClock is the guard's clock for waits: a wait ends only when the test lets every wait run out, and each length
// asked is kept.
type waitClock struct {
	instantClock
	mu      sync.Mutex
	asked   []time.Duration
	started chan struct{}
	expire  chan struct{}
}

func (c *waitClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.asked = append(c.asked, d)
	c.mu.Unlock()
	c.started <- struct{}{}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.expire:
		return nil
	}
}

func (c *waitClock) lengths() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.asked...)
}

type waitSite struct {
	*site
	clock            *waitClock
	caller, stranger string
	release          chan struct{}
}

// newWaitSite routes the waited agent, whose one step holds until the test releases it, with two keys that may run it.
func newWaitSite(t *testing.T, waitCap time.Duration, limit int) *waitSite {
	t.Helper()
	folder := t.TempDir()
	routes, keyPath := filepath.Join(folder, "entries.json"), filepath.Join(folder, "keys.json")
	w := &waitSite{
		clock: &waitClock{started: make(chan struct{}, 8), expire: make(chan struct{})}, caller: freshKey(),
		stranger: freshKey(), release: make(chan struct{}),
	}
	line := func(name, value string) string {
		return `{"name":"` + name + `","hash":"` + keys.Hash(value) + `","permissions":["waited:run"]}`
	}
	if os.WriteFile(routes, []byte(waitedRoutes), 0o600) != nil ||
		os.WriteFile(keyPath, []byte(`{"keys":[`+line("caller", w.caller)+","+line("stranger", w.stranger)+`]}`),
			0o600) != nil {
		t.Fatal("writing the fixtures")
	}
	source := entries.NewSource(routes)
	table, err := source.Read()
	if err != nil {
		t.Fatal(err)
	}
	source.Set(table)
	w.site = newSiteWith(t, func(options *server.Options) {
		options.Entries, options.Clock, options.WaitCap, options.WaitLimit = source, w.clock, waitCap, limit
		options.Door = &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
	})
	t.Cleanup(func() { close(w.release) })
	w.files["waited.json"] = &fstest.MapFile{Data: []byte(waitedPlan)}
	w.expectStatus(http.MethodPost, reloadRoute, "", http.StatusOK)
	w.stub.On("", workertestOutput(map[string]any{"answer": 42.0}))
	return w
}

// hold makes the waited agent's step wait until the test ends.
func (w *waitSite) hold() {
	w.stub.On("a", workertest.Script{Execute: func(ctx context.Context, _ wire.ExecuteRequest) (
		wire.ExecuteResponse, error,
	) {
		select {
		case <-w.release:
		case <-ctx.Done():
		}
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}})
}

func (w *waitSite) send(method, path, key, prefer, body string) answer {
	req, err := http.NewRequestWithContext(context.Background(), method, w.url+path, strings.NewReader(body))
	if err != nil {
		return answer{body: err.Error()}
	}
	req.Header.Set("Content-Type", jsonType)
	req.Header.Set("Authorization", "Bearer "+key)
	if prefer != "" {
		req.Header.Set("Prefer", prefer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return answer{body: err.Error()}
	}
	defer closeBody(resp)
	data, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, body: string(data), header: resp.Header}
}

func TestTD01M75WA7RBAC36EntryReturnsOutputOnTheWayIn(t *testing.T) {
	w := newWaitSite(t, 45*time.Second, 0)
	w.stub.On("a", workertest.Script{Execute: func(ctx context.Context, _ wire.ExecuteRequest) (
		wire.ExecuteResponse, error,
	) {
		select {
		case <-w.clock.started:
		case <-ctx.Done():
		}
		return wire.ExecuteResponse{Output: map[string]any{}}, nil
	}})
	got := w.send(http.MethodPost, waitedPath, w.caller, "wait=600", `{}`)
	if got.status != http.StatusOK || !strings.Contains(got.body, `"output":{"answer":42}`) ||
		!strings.Contains(got.body, `"status":"completed"`) {
		t.Fatalf("got %d %s, want the checked output", got.status, got.body)
	}
	if lengths := w.clock.lengths(); len(lengths) != 1 || lengths[0] != 45*time.Second {
		t.Errorf("the wait asked %v, want the ask of 600 seconds clamped to the cap of 45", lengths)
	}
	if plain := w.send(http.MethodPost, waitedPath, w.caller, "", `{}`); plain.status != http.StatusAccepted {
		t.Errorf("a call that did not ask to wait got %d %s, want 202", plain.status, plain.body)
	}
}

func TestTD01M75WA7RBAC36PastTheCapTheCallerGets202WithTheRunID(t *testing.T) {
	w := newWaitSite(t, 0, 0)
	w.hold()
	answered := make(chan answer, 1)
	go func() { answered <- w.send(http.MethodPost, waitedPath, w.caller, "wait=90", `{}`) }()
	<-w.clock.started
	close(w.clock.expire)
	got := <-answered
	if got.status != http.StatusAccepted || !strings.Contains(got.body, `"runId"`) ||
		strings.Contains(got.body, "output") {
		t.Fatalf("got %d %s, want 202 with the run id", got.status, got.body)
	}
	if lengths := w.clock.lengths(); lengths[0] != 30*time.Second {
		t.Errorf("the wait asked %v, want the default cap of 30 seconds", lengths)
	}
}

func TestTD01M75WA7RBAC37ACallerPastTheWaitLimitGets202AtOnce(t *testing.T) {
	w := newWaitSite(t, 0, 1)
	w.hold()
	answered := make(chan answer, 1)
	go func() { answered <- w.send(http.MethodPost, waitedPath, w.caller, "wait=10", `{}`) }()
	<-w.clock.started
	got := w.send(http.MethodPost, waitedPath, w.caller, "wait=10", `{}`)
	if got.status != http.StatusAccepted || !strings.Contains(got.body, `"runId"`) {
		t.Fatalf("the caller past the limit got %d %s, want 202 with the run id at once", got.status, got.body)
	}
	if lengths := w.clock.lengths(); len(lengths) != 1 {
		t.Errorf("the caller past the limit waited: %v", lengths)
	}
	close(w.clock.expire)
	if first := <-answered; first.status != http.StatusAccepted {
		t.Errorf("the waiting caller got %d %s, want 202 once its wait ran out", first.status, first.body)
	}
}

func TestTD01M75WA7RBAC38AnotherCallerHoldingTheRunIDIsRefused(t *testing.T) {
	w := newWaitSite(t, 0, 0)
	runID := field(t, w.send(http.MethodPost, waitedPath, w.caller, "", `{}`).body, "runId")
	w.engine.Wait()
	for _, path := range []string{"/api/runs/" + runID, "/api/runs/" + runID + "/events"} {
		if got := w.send(http.MethodGet, path, w.stranger, "", ""); got.status != http.StatusForbidden ||
			strings.Contains(got.body, "42") {
			t.Errorf("another caller read %s: %d %s", path, got.status, got.body)
		}
	}
	mine := w.send(http.MethodGet, "/api/runs/"+runID, w.caller, "", "")
	if mine.status != http.StatusOK || !strings.Contains(mine.body, `"answer":42`) {
		t.Errorf("the starting caller got %d %s, want its run with the output", mine.status, mine.body)
	}
}

func TestTD01M75WA7RBAC36MCPToolsCallWaitsTheSameWay(t *testing.T) {
	w := newWaitSite(t, 0, 0)
	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"waited","arguments":{}}}`
	got := w.send(http.MethodPost, mcpPath, w.caller, "wait=5", call)
	if got.status != http.StatusOK || !strings.Contains(got.body, `\"output\":{\"answer\":42}`) {
		t.Fatalf("got %d %s, want the checked output in the tool's answer", got.status, got.body)
	}
	plain := w.send(http.MethodPost, mcpPath, w.caller, "", call)
	if !strings.Contains(plain.body, `\"runId\"`) || strings.Contains(plain.body, "output") {
		t.Errorf("a call that did not ask to wait got %s, want the run id alone", plain.body)
	}
}
