package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const nudgedPlan = `{"plan":1,"agent":"nudged","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
	`"approvers":["lead"],"via":{"email":true},"remindAfter":"1h","escalateAfter":"2h","escalateTo":["manager"],` +
	`"within":"3h"}]}`

const (
	nudgedAgent = "nudged"
	guardHost   = "127.0.0.1:4317"
	policiesSet = "policies"
)

const nudgedRoute = `{"kind":"http","address":"/nudged","agent":"nudged","file":"entries/agents.ts",` +
	`"auth":{"kind":"api-key"},"public":false}`

// The compiled store choice and connections a wake guard reads, and the choice of the Postgres connection db.
const (
	storeChoice     = ".baori/store.json"
	connectionsFile = ".baori/connections.json"
	postgresChoice  = `{"store":1,"connection":"db"}`
)

func routesOf(routes ...string) string {
	return `{"entries":1,"routes":[` + strings.Join(routes, ",") + `]}`
}

// lockedBuffer is a log both a guard's goroutines and the test read.
type lockedBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// wakeGuard is a project a guard serves on its embedded store with --wakes eventbridge, past the refusal of that store
// serve and guard wake give, with a recorder in place of the driver and a clock the test moves, and that guard wake
// then runs on with serve stopped.
type wakeGuard struct {
	// stop ends the guard inMode started last.
	stop     func()
	t        *testing.T
	options  serveOptions
	clock    *scheduler.ManualClock
	recorder *wakestest.Recorder
	logs     *lockedBuffer
	env      func(string) string
}

func slotAt(hour int) time.Time {
	return time.Date(2026, 11, 18, hour, 0, 0, 0, time.UTC)
}

func newWakeGuard(t *testing.T, plans map[string]string, routes string) *wakeGuard {
	t.Helper()
	dir := inProject(t, "storage/\n")
	for name, text := range plans {
		writeFile(t, filepath.Join(".baori/plans", name+".json"), text)
	}
	writeFile(t, ".baori/entries.json", routes)
	worker := httptest.NewServer(workertest.New().Handler())
	t.Cleanup(worker.Close)
	return &wakeGuard{
		t: t, clock: scheduler.NewManualClock(slotAt(9)), recorder: &wakestest.Recorder{}, logs: &lockedBuffer{},
		options: serveOptions{
			Plans: ".baori/plans", Entries: ".baori/entries.json", Worker: worker.URL, Mode: engine.ModeFakes,
			Store: filepath.Join(dir, embedded.DefaultPath), StoreConfig: storeChoice, Connections: connectionsFile,
			Approvers: ".baori/approvers.json", Wakes: wakesEventBridge, WaitCap: time.Second,
		},
	}
}

func (g *wakeGuard) serving() serving {
	s := serving{
		options: g.options, logger: slog.New(slog.NewJSONHandler(g.logs, nil)), clock: g.clock,
		env:   func(string) string { return "" },
		fence: connections.Fence{Resolver: noResolver{}},
	}
	if g.env != nil {
		s.env = g.env
	}
	if g.recorder != nil {
		s.wakes = g.recorder
	}
	return s
}

// startRun wires the guard as serve does, starts a run of an agent through the API and stops once the run is at
// rest and its wakes are armed.
func (g *wakeGuard) startRun(agent string) string {
	g.t.Helper()
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	w := apiPost(api.Handler(), "/api/runs", `{"agent":"`+agent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &run); err != nil || run.RunID == "" {
		g.t.Fatalf("starting %s gave %d %s", agent, w.Code, w.Body.String())
	}
	e.Wait()
	return run.RunID
}

// apiPost sends a request to the guard's API from this machine with the dev key.
func apiPost(handler http.Handler, path, body string) *httptest.ResponseRecorder {
	return apiSend(handler, http.MethodPost, path, body)
}

// apiSend sends a request with the dev key from the guard's own machine.
func apiSend(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr, r.Host = "127.0.0.1:5000", guardHost
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func slogTo(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, nil))
}

func with(env map[string]string, key, value string) func(string) string {
	return func(name string) string {
		if name == key {
			return value
		}
		return env[name]
	}
}

func without(env map[string]string, key string) func(string) string {
	return with(env, key, "")
}

func refundPlan(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../../../packages/contract/examples/refund/plan.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// wake runs guard wake for one wake at a time on the clock, with serve stopped.
func (g *wakeGuard) wake(wake wakes.Wake, now time.Time) (string, error) {
	g.t.Helper()
	g.clock.Set(now)
	return handleChecked(context.Background(), g.serving(), wake)
}

// armed is the one-time wake the recorder was asked to arm under a name that starts as given.
func (g *wakeGuard) armed(start string) wakes.Wake {
	g.t.Helper()
	for _, call := range g.recorder.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, start) {
			return call.Wake
		}
	}
	g.t.Fatalf("no wake starting %s was armed: %+v", start, g.recorder.Calls())
	return wakes.Wake{}
}

// kept opens the store as the guard left it, for a look that closes it again.
func (g *wakeGuard) kept(look func(held store.Store)) {
	g.t.Helper()
	s := g.serving()
	s.waking = true
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("opening the store: %v", err)
	}
	defer func() { _ = opened.Close() }()
	look(opened.Store)
}

func namedIn(t *testing.T, held store.Store, runID string) map[string]int {
	t.Helper()
	found, err := held.Events(runID, 0)
	if err != nil {
		t.Fatalf("reading the events: %v", err)
	}
	counted := map[string]int{}
	for _, event := range found {
		counted[event.Name]++
	}
	return counted
}

func TestAC83WithServeStoppedGuardWakeSendsTheReminderAndEscalationAndExpiresTheApproval(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(nudgedRoute))
	runID := g.startRun(nudgedAgent)
	for _, start := range []string{"remind-", "escalate-", "expire-"} {
		wake := g.armed(start)
		if outcome, err := g.wake(wake, wake.At.Add(5*time.Second)); outcome != wakes.OutcomeSwept || err != nil {
			t.Fatalf("the %s wake gave %s and %v", start, outcome, err)
		}
	}
	var counted map[string]int
	var run store.Run
	var err error
	g.kept(func(held store.Store) {
		counted = namedIn(t, held, runID)
		run, _, err = held.LoadRun(runID)
	})
	if counted[events.NameApprovalReminded] != 1 || counted[events.NameApprovalEscalated] != 1 ||
		counted[events.NameApprovalExpired] != 1 || err != nil || run.Status != store.RunStopped {
		t.Errorf("got the events %v on a %s run (%v)", counted, run.Status, err)
	}
}

func TestAC89TheApproverSeesTheApprovalExpiredAtItsArmedDeadline(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(nudgedRoute))
	runID := g.startRun(nudgedAgent)
	deadline := g.armed("expire-")
	if _, err := g.wake(deadline, deadline.At); err != nil {
		t.Fatal(err)
	}
	var pending []store.Approval
	var run store.Run
	var err error
	g.kept(func(held store.Store) {
		pending, err = held.PendingApprovals()
		run, _, _ = held.LoadRun(runID)
	})
	if err != nil || len(pending) != 0 || run.Status != store.RunStopped {
		t.Errorf("at the deadline %d approvals are pending and the run is %s (%v)", len(pending), run.Status, err)
	}
}

func TestAC92AMalformedWakeExitsNonZeroAndOpensNothing(t *testing.T) {
	inProject(t, "storage/\n")
	cases := map[string]string{
		"not JSON":        `{`,
		"an unknown kind": `{"kind":"reboot","name":"route-a","at":"2026-11-18T09:00:00Z"}`,
		"no time":         `{"kind":"route","name":"route-a"}`,
		"a bad time":      `{"kind":"route","name":"route-a","at":"soon"}`,
	}
	for name, payload := range cases {
		err := runWake(context.Background(), []string{"--wake=" + payload}, strings.NewReader(""), discard())
		if err == nil || !strings.Contains(err.Error(), "guard wake") {
			t.Errorf("%s gave %v", name, err)
		}
		if _, statErr := os.Stat(embedded.DefaultPath); statErr == nil {
			t.Fatalf("%s opened the store", name)
		}
	}
	err := runWake(context.Background(), nil, strings.NewReader(`{"kind":"sweep"}`), discard())
	if err == nil {
		t.Error("a wake read from standard input with no name was handled")
	}
	if err := runWake(context.Background(), []string{"--wakes=inside", "--wake={}"}, nil, discard()); err == nil ||
		!strings.Contains(err.Error(), "--wakes eventbridge only") {
		t.Errorf("guard wake under --wakes inside gave %v", err)
	}
}

func TestAC67GuardWakeTakesTheTimeItsInvocationHasLeftAndAServerHasNoEnd(t *testing.T) {
	options, err := parseCommand(wakeCommandName, []string{"--time-left=14m"})
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		clock, want := scheduler.NewManualClock(slotAt(9)), slotAt(9).Add(14*time.Minute)
		if got := invocationEnd(serving{options: options, clock: clock}); !got.Equal(want) {
			t.Errorf("the invocation ends at %v, want %v", got, want)
		}
	})
	if _, err := parseServe([]string{"--time-left=14m"}); err == nil {
		t.Error("guard serve took --time-left")
	}
	if got := invocationEnd(serving{}); !got.IsZero() {
		t.Errorf("a server's invocation ends at %v", got)
	}
}
