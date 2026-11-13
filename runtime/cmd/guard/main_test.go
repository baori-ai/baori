package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	validFlags   = "--addr=127.0.0.1:0"
	memoryFlag   = "--store=memory"
	serveCommand = "serve"
	notLoopback  = "not a loopback address"
	liveFlag     = "--mode=live"
)

func discard() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func TestVersionKeepsWorking(t *testing.T) {
	if err := run([]string{"version"}); err != nil {
		t.Errorf("got %v", err)
	}
}

// @obligation AC-24
func TestBadCommandsAndFlagsAnswerASentence(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no command", nil, "name a command"},
		{"unknown command", []string{"dance"}, `"dance" is not a command`},
		{"unknown flag", []string{serveCommand, "--nope"}, "it takes --addr"},
		{"AC-31 no clock flag", []string{serveCommand, "--clock=2026-11-07T06:00:00Z"}, "it takes --addr"},
		{"stray argument", []string{serveCommand, "extra"}, "takes no arguments"},
		{"bad mode", []string{serveCommand, "--mode=replay"}, "--mode is fakes or live"},
		{"remote address", []string{serveCommand, "--addr=0.0.0.0:4317"}, notLoopback},
		{"all interfaces", []string{serveCommand, "--addr=:4317"}, notLoopback},
		{"no port", []string{serveCommand, "--addr=localhost"}, notLoopback},
		{"a host name", []string{serveCommand, "--addr=example.org:80"}, notLoopback},
		{"missing plans", []string{serveCommand, validFlags, memoryFlag, "--plans=/nonexistent/plans"}, "plans directory"},
		{"a port that cannot be", []string{serveCommand, "--addr=127.0.0.1:99999"}, "listening on"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args)
			if err == nil {
				t.Fatalf("got no error, want one containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestTheViewFlagHandsTheFolderToTheGuard(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "index.html"), []byte("<title>x</title>"), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	opts := options(t)
	parsed, err := parseServe([]string{"--view=" + folder, "--store=memory"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	opts.view = parsed.view
	e, api, err := wire(context.Background(), serving{options: opts, logger: discard()})
	if err != nil {
		t.Fatalf("wire: %v", err)
	}
	defer e.Close()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:4317/", http.NoBody)
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<title>x</title>") {
		t.Errorf("got %d %q, want the page", w.Code, w.Body.String())
	}
}

func TestLoopbackAddressesAreAllowedAndTheFlagAllowsTheRest(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"ipv4", []string{"--addr=127.0.0.1:4317"}},
		{"ipv6", []string{"--addr=[::1]:4317"}},
		{"localhost", []string{"--addr=localhost:4317"}},
		{"remote with the flag", []string{"--addr=0.0.0.0:4317", "--allow-remote"}},
		{"the default", nil},
		{"live mode", []string{liveFlag}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseServe(tc.args); err != nil {
				t.Errorf("got %v", err)
			}
		})
	}
}

func plansDir(t *testing.T) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "refund.json"), data, 0o600); err != nil {
		t.Fatalf("writing the plan: %v", err)
	}
	return dir
}

func options(t *testing.T) serveOptions {
	t.Helper()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	return serveOptions{plans: plansDir(t), worker: gone.URL, mode: "fakes", store: testStore(t)}
}

// testStore is the --store a test guard runs on: memory, or a fresh embedded file when the suite asks for it.
func testStore(t *testing.T) string {
	t.Helper()
	if storetest.OnEmbedded() {
		return filepath.Join(t.TempDir(), "storage", "baori.db")
	}
	return storeMemory
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return listener
}

func get(ctx context.Context, t *testing.T, url string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	req.Header.Set("Authorization", "Bearer "+keys.DevKey)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

// @obligation AC-19
func TestServeAnswersTheAPIAndStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	listener := listen(t)
	url := "http://" + listener.Addr().String()
	var owner sync.WaitGroup
	var served error
	owner.Go(func() { served = serve(ctx, listener, serving{options: options(t), logger: discard()}) })
	answer := get(ctx, t, url+"/api/agents")
	if !strings.Contains(answer, `"agent":"refund"`) {
		t.Errorf("got %s, want the refund plan listed", answer)
	}
	cancel()
	owner.Wait()
	if served != nil {
		t.Errorf("serve returned %v, want a clean stop", served)
	}
	if _, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", listener.Addr().String()); err == nil {
		t.Errorf("the port still answers after stopping")
	}
}

func TestRunServeStopsCleanlyOnAFreePort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runServe(ctx, []string{validFlags, memoryFlag, "--plans=" + plansDir(t)}); err != nil {
		t.Errorf("got %v", err)
	}
}

// @obligation AC-19
func TestOutsideEventsFromAnotherMachineAreRefused(t *testing.T) {
	ctx := context.Background()
	e, api, err := wire(ctx, serving{options: options(t), logger: discard()})
	if err != nil {
		t.Fatalf("wire: %v", err)
	}
	defer e.Close()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/events", strings.NewReader(`{"name":"x"}`))
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	r.RemoteAddr = "10.0.0.5:5000"
	r.Host = "127.0.0.1:4317"
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("got %d, want 403", w.Code)
	}
}

func TestTheAllowRemoteFlagDecidesWhichHostsAreAnswered(t *testing.T) {
	cases := []struct {
		name  string
		allow bool
		want  int
	}{
		{"without the flag", false, http.StatusForbidden},
		{"with the flag", true, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			opts := options(t)
			opts.allowRemote = tc.allow
			e, api, err := wire(ctx, serving{options: opts, logger: discard()})
			if err != nil {
				t.Fatalf("wire: %v", err)
			}
			defer e.Close()
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/agents", http.NoBody)
			r.Header.Set("Authorization", "Bearer "+keys.DevKey)
			r.Host = "guard.example:4317"
			w := httptest.NewRecorder()
			api.Handler().ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Errorf("got %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestAWorkerThatDoesNotAnswerIsLoggedAtStartAndServeGoesOn(t *testing.T) {
	var logged bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logged, nil))
	ctx := context.Background()
	opts := options(t)
	e, _, err := wire(ctx, serving{options: opts, logger: logger})
	if err != nil {
		t.Fatalf("wire: %v", err)
	}
	defer e.Close()
	text := logged.String()
	if !strings.Contains(text, "the worker does not answer") || !strings.Contains(text, opts.worker) {
		t.Errorf("got %q, want a warning naming the worker", text)
	}
}

func TestServeReportsAListenerThatFails(t *testing.T) {
	listener := listen(t)
	if err := listener.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	err := serve(context.Background(), listener, serving{options: options(t), logger: discard()})
	if err == nil {
		t.Errorf("got no error, want the listener's")
	}
}

func TestAPlansDirectoryThatIsMissingClosesTheListener(t *testing.T) {
	listener := listen(t)
	opts := options(t)
	opts.plans = "/nonexistent/plans"
	err := serve(context.Background(), listener, serving{options: opts, logger: discard()})
	if err == nil {
		t.Fatalf("got no error, want the directory's")
	}
	if _, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", listener.Addr().String()); err == nil {
		t.Errorf("the listener was left open")
	}
}

func TestAGuardStartingOnAMistypedPlanListsTheRefusalAndStartsNoRun(t *testing.T) {
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	opts := options(t)
	opts.plans = t.TempDir()
	broken := strings.Replace(string(data), `"access": "write"`, `"access": "wirte"`, 1)
	if err := os.WriteFile(filepath.Join(opts.plans, "refund.json"), []byte(broken), 0o600); err != nil {
		t.Fatalf("writing the plan: %v", err)
	}
	e, api, err := wire(context.Background(), serving{options: opts, logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("wire: %v", err)
	}
	defer e.Close()
	web := httptest.NewServer(api.Handler())
	defer web.Close()
	if got := get(context.Background(), t, web.URL+"/api/agents"); !strings.Contains(got, `\"wirte\"`) {
		t.Errorf("got %s, want the refusal listed", got)
	}
}

const timedPlan = `{"plan":1,"agent":"timed","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
	`"approvers":["lead"],"via":{"email":true},"within":"1s"}]}`

const timedRoute = `{"entries":1,"routes":[{"kind":"http","address":"/timed","agent":"timed",` +
	`"file":"entries/agents.ts","auth":{"kind":"api-key"},"public":false}]}`

func TestServeSweepsSoAnUnansweredApprovalStopsItsRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "timed.json"), []byte(timedPlan), 0o600); err != nil {
		t.Fatalf("writing the plan: %v", err)
	}
	worker := httptest.NewServer(workertest.New().Handler())
	defer worker.Close()
	listener := listen(t)
	url := "http://" + listener.Addr().String()
	var owner sync.WaitGroup
	routes := filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(routes, []byte(timedRoute), 0o600); err != nil {
		t.Fatalf("writing the routes: %v", err)
	}
	opts := serveOptions{plans: dir, entries: routes, worker: worker.URL, mode: "fakes", store: storeMemory}
	owner.Go(func() { _ = serve(ctx, listener, serving{options: opts, logger: discard()}) })
	defer owner.Wait()
	defer cancel()
	started := post(ctx, t, url+"/api/runs", `{"agent":"timed"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal([]byte(started), &run); err != nil {
		t.Fatalf("reading %s: %v", started, err)
	}
	stream := get(ctx, t, url+"/api/runs/"+run.RunID+"/events")
	if !strings.Contains(stream, "approval.expired") || !strings.Contains(stream, `"outcome":"stopped"`) {
		t.Errorf("got %s, want the run stopped by approval.expired", stream)
	}
}

func post(ctx context.Context, t *testing.T, url, body string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+keys.DevKey)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(data)
}

const openRoute = `{"entries":1,"routes":[{"kind":"http","address":"/status","agent":"refund",` +
	`"file":"entries/agents.ts","auth":{"kind":"none"},"public":true}]}`

func TestFR42AllowRemoteRefusesToStartWithAnOpenRoute(t *testing.T) {
	opts := options(t)
	opts.entries = filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(opts.entries, []byte(openRoute), 0o600); err != nil {
		t.Fatal(err)
	}
	opts.allowRemote = true
	if _, _, err := wire(context.Background(), serving{options: opts, logger: discard()}); err == nil ||
		!strings.Contains(err.Error(), "--allow-remote is refused while entries.json holds an open route") {
		t.Errorf("got %v, want the refusal", err)
	}
	opts.allowRemote = false
	e, _, err := wire(context.Background(), serving{options: opts, logger: discard()})
	if err != nil {
		t.Fatalf("a local guard with an open route: %v", err)
	}
	e.Close()
}

func TestAc9TheGuardLoadsTheConnectionsFileAndHoldsNoneWhenItIsMissing(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "connections.json")
	text := `{"format":1,"connections":{"carrier":` +
		`{"driver":"http","settings":{},"env":[],"hosts":["api.carrier.example"]}}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	parsed, err := parseServe([]string{"--connections=" + file, liveFlag})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	table := loadConnections(serving{options: parsed, logger: discard()})
	if table == nil || !table.Allows("carrier", "api.carrier.example") {
		t.Fatalf("the compiled hosts must reach the engine, got %+v", table)
	}
	parsed.connections = filepath.Join(folder, "missing.json")
	if table := loadConnections(serving{options: parsed, logger: discard()}); table != nil {
		t.Fatalf("a missing file must hold no connections, got %+v", table)
	}
}

func TestTheGuardLoadsTheToolsFileAndHoldsNoneWhenItCannotBeRead(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "tools.json")
	text := `{"format":1,"tools":{"tracker/create-issue":{"connection":"tracker","source":"mcp","access":"write",` +
		`"name":"create_issue","description":"Opens an issue.","input":{"type":"object"},"output":{"type":"object"},` +
		`"hash":"sha256:70cc50da46e047afb0a683b67cc1d42abd1ab43161248901ff36c567450f5439"}}}`
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatalf("writing: %v", err)
	}
	parsed, err := parseServe([]string{"--tools=" + file, liveFlag})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	table := loadTools(serving{options: parsed, logger: discard()})
	if _, ok := table.Find("tracker/create-issue"); !ok {
		t.Fatalf("the compiled tools must reach the engine, got %+v", table)
	}
	parsed.tools = filepath.Join(folder, "missing.json")
	if table := loadTools(serving{options: parsed, logger: discard()}); table == nil || len(table.Tools) != 0 {
		t.Fatalf("a missing file must be the empty table, got %+v", table)
	}
	parsed.tools = folder
	if table := loadTools(serving{options: parsed, logger: discard()}); table != nil {
		t.Fatalf("a file that cannot be read must hold no tools, got %+v", table)
	}
}

func TestOnlyALiveGuardBuildsWhatCallsTheMcpConnections(t *testing.T) {
	fakes := serving{options: serveOptions{mode: engine.ModeFakes}, logger: discard(), env: osEnv}
	if connectorOf(fakes, nil) != nil {
		t.Error("a guard on fakes must build nothing that reaches a server")
	}
	live := serving{options: serveOptions{mode: engine.ModeLive}, logger: discard(), env: osEnv}
	if connectorOf(live, nil) == nil {
		t.Error("a live guard must build its callers")
	}
}
