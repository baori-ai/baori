package main

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/compiled"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func TestAGuardStartingOnAMistypedPlanListsTheRefusalAndStartsNoRun(t *testing.T) {
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	opts := options(t)
	opts.Plans = t.TempDir()
	broken := strings.Replace(string(data), `"access": "write"`, `"access": "wirte"`, 1)
	if err := os.WriteFile(filepath.Join(opts.Plans, "refund.json"), []byte(broken), 0o600); err != nil {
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
	opts := serveOptions{Plans: dir, Entries: routes, Worker: worker.URL, Mode: "fakes", Store: storeMemory}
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
	opts.Entries = filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(opts.Entries, []byte(openRoute), 0o600); err != nil {
		t.Fatal(err)
	}
	opts.AllowRemote = true
	if _, _, err := wire(context.Background(), serving{options: opts, logger: discard()}); err == nil ||
		!strings.Contains(err.Error(), "--allow-remote is refused while entries.json holds an open route") {
		t.Errorf("got %v, want the refusal", err)
	}
	opts.AllowRemote = false
	e, _, err := wire(context.Background(), serving{options: opts, logger: discard()})
	if err != nil {
		t.Fatalf("a local guard with an open route: %v", err)
	}
	e.Close()
}

func liveFlags(t *testing.T, flag string) serveOptions {
	t.Helper()
	parsed, err := parseServe([]string{flag, liveFlag})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return parsed
}

func TestAc9TheGuardLoadsTheConnectionsFileAndHoldsNoneWhenItIsMissing(t *testing.T) {
	parsed := liveFlags(t, "--connections="+filepath.Join(t.TempDir(), "missing.json"))
	if table := compiled.Connections(parsed.Connections, parsed.Mode == engine.ModeLive, discard()); table != nil {
		t.Fatalf("a missing connections file given to the guard must hold no connections, got %+v", table)
	}
}

func TestTheGuardLoadsTheToolsFileAndHoldsNoneWhenItCannotBeRead(t *testing.T) {
	folder := t.TempDir()
	parsed := liveFlags(t, "--tools="+folder)
	if table := compiled.Tools(parsed.Tools, parsed.Mode == engine.ModeLive, discard()); table != nil {
		t.Fatalf("a tools file the guard cannot read must hold no tools, got %+v", table)
	}
	parsed = liveFlags(t, "--tools="+filepath.Join(folder, "missing.json"))
	table := compiled.Tools(parsed.Tools, parsed.Mode == engine.ModeLive, discard())
	if table == nil || len(table.Tools) != 0 {
		t.Fatalf("a missing tools file given to the guard must be the empty table, got %+v", table)
	}
}

func TestOnlyALiveGuardBuildsWhatCallsTheMcpConnections(t *testing.T) {
	fakes := serving{options: serveOptions{Mode: engine.ModeFakes}, logger: discard(), env: osEnv}
	if connectorOf(t.Context(), fakes, nil, nil, nil, nil) != nil {
		t.Error("a guard on fakes must build nothing that reaches a server")
	}
	live := serving{options: serveOptions{Mode: engine.ModeLive}, logger: discard(), env: osEnv}
	if connectorOf(t.Context(), live, nil, nil, nil, nil) == nil {
		t.Error("a live guard must build its callers")
	}
}
