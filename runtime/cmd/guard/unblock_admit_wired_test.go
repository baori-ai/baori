package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/store"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The customer's own agent and the store agent the wired guard runs, each a held first step and a second step, and
// the customer agent's budget the applied settings change.
const (
	unblockEnvironment = "production"
	customerAgent      = "work"
	customerPlan       = `{"plan":1,"agent":"work","version":"1.0.0",` +
		`"budget":{"run":{"money":{"amount":0.05,"currency":"EUR"}}},"steps":[` + unblockSteps + `]}`
	storePlan    = `{"plan":1,"agent":"momo","version":"1.0.0","steps":[` + unblockSteps + `]}`
	unblockSteps = `{"id":"first","kind":"tool","tool":"first","access":"read"},` +
		`{"id":"second","kind":"tool","tool":"second","access":"read"}`
)

// heldFirst holds every call of the first step until it is let go, and tells each one as it comes in.
type heldFirst struct {
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (h *heldFirst) letGo() { h.once.Do(func() { close(h.release) }) }

// unblockGuard is a guard wired as serve wires it, over the two plans, a stub worker, a licence folder holding the
// store agent's licence kit, an applied settings folder the applied config versions are written to and the guard's
// own state folder the day's count is kept in.
type unblockGuard struct {
	t        *testing.T
	kit      licencetest.Kit
	licences string
	applied  string
	state    string
	plans    string
	entries  string
	stub     *workertest.Stub
	worker   string
	held     *heldFirst
	e        *engine.Engine
	handler  http.Handler
}

func newUnblockGuard(t *testing.T) *unblockGuard {
	t.Helper()
	g := &unblockGuard{
		t: t, kit: licencetest.New(t, licence.Momo), licences: t.TempDir(), applied: t.TempDir(),
		state: t.TempDir(), plans: t.TempDir(), stub: workertest.New(),
	}
	for name, text := range map[string]string{customerAgent: customerPlan, licence.Momo: storePlan} {
		if err := os.WriteFile(filepath.Join(g.plans, name+".json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	routes := `{"entries":1,"routes":[` + routeOf(customerAgent) + `,` + routeOf(licence.Momo) + `]}`
	g.entries = filepath.Join(t.TempDir(), "entries.json")
	if err := os.WriteFile(g.entries, []byte(routes), 0o600); err != nil {
		t.Fatal(err)
	}
	g.hold()
	worker := httptest.NewServer(g.stub.Handler())
	t.Cleanup(worker.Close)
	g.worker = worker.URL
	return g
}

// routeOf is an http route to the agent behind an api key.
func routeOf(agent string) string {
	return `{"kind":"http","address":"/` + agent + `","agent":"` + agent + `","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
}

// hold makes the first step of every run from now on wait until letGo.
func (g *unblockGuard) hold() *heldFirst {
	held := &heldFirst{entered: make(chan struct{}), release: make(chan struct{})}
	g.held = held
	g.stub.On("first", workertest.Script{
		Execute: func(ctx context.Context, _ workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			select {
			case held.entered <- struct{}{}:
			case <-ctx.Done():
			}
			select {
			case <-held.release:
			case <-ctx.Done():
			}
			return workerwire.ExecuteResponse{Output: map[string]any{}}, nil
		},
	})
	return held
}

// env is the guard's settings: the kit's licence folder and keys, the applied settings and state folders and the
// environment.
func (g *unblockGuard) env() func(string) string {
	keys := g.kit.Env(g.t, g.licences)
	return func(name string) string {
		switch name {
		case settings.AppliedDirSetting:
			return g.applied
		case settings.GuardStateSetting:
			return g.state
		case framewire.PeersEnvironment:
			return unblockEnvironment
		}
		return keys(name)
	}
}

// wire wires the guard as serve does; a second call is a restart over the same folders.
func (g *unblockGuard) wire() {
	g.t.Helper()
	if g.e != nil {
		g.e.Close()
	}
	opts := serveOptions{
		Plans: g.plans, Entries: g.entries, Worker: g.worker, Mode: engine.ModeFakes,
		Store: storeMemory,
	}
	e, api, err := wire(context.Background(), serving{options: opts, logger: slog.New(slog.DiscardHandler), env: g.env()})
	if err != nil {
		g.t.Fatalf("wiring the guard: %v", err)
	}
	g.t.Cleanup(e.Close)
	g.e, g.handler = e, api.Handler()
}

// start asks the guard's API for a run of the agent and gives its id, or the refusal's status and body.
func (g *unblockGuard) start(agent string) (string, int, string) {
	g.t.Helper()
	w := apiPost(g.handler, "/api/runs", `{"agent":"`+agent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &run)
	return run.RunID, w.Code, w.Body.String()
}

// started starts a run and fails the test unless it was accepted.
func (g *unblockGuard) started(agent string) string {
	g.t.Helper()
	runID, status, body := g.start(agent)
	if runID == "" || status != http.StatusAccepted {
		g.t.Fatalf("a run of %s was not started: %d %s", agent, status, body)
	}
	return runID
}

// entered waits until a run reaches its held first step.
func (g *unblockGuard) entered() {
	g.t.Helper()
	select {
	case <-g.held.entered:
	case <-time.After(10 * time.Second):
		g.t.Fatal("no run reached its first step")
	}
}

// read reads a run through the guard's API: its status and the run money budget of the plan it took.
func (g *unblockGuard) read(runID string) (string, float64) {
	g.t.Helper()
	w := apiSend(g.handler, http.MethodGet, "/api/runs/"+runID, "")
	var answer struct {
		Run  store.Run `json:"run"`
		Plan struct {
			Budget struct {
				Run struct {
					Money struct {
						Amount float64 `json:"amount"`
					} `json:"money"`
				} `json:"run"`
			} `json:"budget"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != http.StatusOK {
		g.t.Fatalf("reading run %s gave %d %s", runID, w.Code, w.Body.String())
	}
	return answer.Run.Status, answer.Plan.Budget.Run.Money.Amount
}

// apply writes a config version for the agent into the applied settings folder, as the connector's config road does.
func (g *unblockGuard) apply(agent string, sequence int64, values ...contract.SettingValue) {
	g.t.Helper()
	payload, err := json.Marshal(map[string]any{
		"schema_version": "1.0.0", "doc_type": "baori.config-version", "config_id": "01M8XC0000000000000000000A",
		"agent": agent, "environment": unblockEnvironment, "sequence": sequence, "created_at": "2026-12-03T09:00:00Z",
		"made_for": "sha256:" + strings.Repeat("5e", 32), "values": values,
	})
	if err != nil {
		g.t.Fatal(err)
	}
	applied := settings.Applied{
		Agent: agent, Environment: unblockEnvironment, Sequence: sequence, Digest: settings.DigestOf(payload),
		Payload: payload,
	}
	if err := (&settings.Store{Dir: g.applied}).Put(applied); err != nil {
		g.t.Fatal(err)
	}
}
