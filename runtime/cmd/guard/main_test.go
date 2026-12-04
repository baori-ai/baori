package main

import (
	"bytes"
	"context"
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
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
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
		{"AC-17 a page size below zero", []string{serveCommand, "--page-size=-1"}, "--page-size is 0 or more"},
		{
			"AC-26 lanes that are no setting",
			[]string{serveCommand, "--lanes=sideways"},
			"--lanes is policy, in-order or shuffled",
		},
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
	if w.Code != http.StatusUnauthorized {
		t.Errorf("got %d, want 401, as the dev key passes from this machine only", w.Code)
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
			r.RemoteAddr = "127.0.0.1:5000"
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

func TestGuardMcpThroughTheMainDoorNamesItsUsage(t *testing.T) {
	if err := run([]string{"mcp"}); err == nil || !strings.Contains(err.Error(), "guard mcp: use") {
		t.Errorf("got %v, want the guard mcp usage", err)
	}
}

// stopped says whether the context ends within a moment.
func stopped(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

func TestAC1903TheParentPidFlagIsTakenOutAndOnlyWhenGiven(t *testing.T) {
	for _, c := range []struct {
		args []string
		pid  int
		rest string
	}{
		{[]string{"--mode=live", "--parent-pid", "4242", "--store=memory"}, 4242, "--mode=live --store=memory"},
		{[]string{"--parent-pid=7"}, 7, ""},
		{[]string{validFlags}, 0, validFlags},
	} {
		pid, rest, err := takeParentPID(c.args)
		if err != nil || pid != c.pid || strings.Join(rest, " ") != c.rest {
			t.Errorf("%v read %d, %v, %v", c.args, pid, rest, err)
		}
	}
	if _, _, err := takeParentPID([]string{"--parent-pid", "soon"}); err == nil || !strings.Contains(err.Error(), "soon") {
		t.Errorf("a bad process number answered %v", err)
	}
	_, err := parseCommand(serveCommandName, []string{"--nope"})
	if err == nil || !strings.Contains(err.Error(), "--parent-pid") {
		t.Errorf("the serve usage does not name --parent-pid: %v", err)
	}
}

func TestAC1903AGuardWithAParentPidStopsWhenStandardInputClosesOrItsParentChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		here := func() int { return 4242 }
		reader, writer := io.Pipe()
		ctx, release := watchParent(context.Background(), 4242, reader, here, 10*time.Millisecond)
		defer release()
		time.Sleep(100 * time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Fatal("the guard stopped with its parent there and its input open")
		}
		_ = writer.Close()
		if !stopped(ctx) {
			t.Error("the guard kept running after its standard input closed")
		}
		open, openWriter := io.Pipe()
		defer func() { _ = openWriter.Close() }()
		var parent sync.Mutex
		current := 4242
		moved := func() int {
			parent.Lock()
			defer parent.Unlock()
			return current
		}
		ctx, release = watchParent(context.Background(), 4242, open, moved, 10*time.Millisecond)
		defer release()
		parent.Lock()
		current = 1
		parent.Unlock()
		if !stopped(ctx) {
			t.Error("the guard kept running after its parent changed")
		}
	})
}

func TestAC1903WithoutTheFlagAGuardKeepsRunningWithStandardInputClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		_ = writer.Close()
		ctx, release := watchParent(context.Background(), 0, reader, func() int { return 1 }, time.Millisecond)
		defer release()
		time.Sleep(50 * time.Millisecond)
		synctest.Wait()
		if ctx.Err() != nil {
			t.Error("a guard without --parent-pid stopped")
		}
	})
}
