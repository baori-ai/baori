package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/egret/settings"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/plan"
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
// store agent's licence kit and a connector folder the applied config versions are written to.
type unblockGuard struct {
	t         *testing.T
	kit       licencetest.Kit
	licences  string
	connector string
	plans     string
	entries   string
	stub      *workertest.Stub
	worker    string
	held      *heldFirst
	e         *engine.Engine
	handler   http.Handler
}

func newUnblockGuard(t *testing.T) *unblockGuard {
	t.Helper()
	g := &unblockGuard{
		t: t, kit: licencetest.New(t, licence.Momo), licences: t.TempDir(), connector: t.TempDir(),
		plans: t.TempDir(), stub: workertest.New(),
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

// env is the guard's settings: the kit's licence folder and keys, the connector folder and the environment.
func (g *unblockGuard) env() func(string) string {
	keys := g.kit.Env(g.t, g.licences)
	return func(name string) string {
		switch name {
		case connectorDirSetting:
			return g.connector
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
		plans: g.plans, entries: g.entries, worker: g.worker, mode: engine.ModeFakes,
		store: storeMemory,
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

// apply writes a config version for the agent into the connector folder, as the connector's config road does.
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
	if err := (&settings.Store{Dir: g.connector}).Put(applied); err != nil {
		g.t.Fatal(err)
	}
}

// settingOf is one value of a config version, its value given as JSON.
func settingOf(key, kind, value string) contract.SettingValue {
	return contract.SettingValue{
		Key: contract.SettingKey(key), Type: contract.SettingType(kind), Value: json.RawMessage(value),
	}
}

// licence holds a store licence of the given state issued ago before now in the licence folder.
func (g *unblockGuard) licence(state string, ago time.Duration) {
	g.t.Helper()
	g.kit.Hold(g.t, g.licences, g.kit.Licence(time.Now().Add(-ago), state))
}

func (g *unblockGuard) calls(path string) int {
	return len(g.stub.CallsTo(workertest.EndpointExecute, path))
}

// @obligation AC-91
// TestAC91ThroughServeANewRunTakesTheAppliedConfigAndARunningRunKeepsItsOwn proves guard serve sets the settings
// overlay over the connector's folder: a run going when a config version applies keeps the budget it started with,
// and the next run takes the applied one.
func TestAC91ThroughServeANewRunTakesTheAppliedConfigAndARunningRunKeepsItsOwn(t *testing.T) {
	g := newUnblockGuard(t)
	g.wire()
	running := g.started(customerAgent)
	g.entered()
	g.apply(customerAgent, 1, settingOf(settings.KeyBudgetRun, "money", `{"amount_minor":500,"currency":"EUR"}`))
	fresh := g.started(customerAgent)
	g.entered()
	g.held.letGo()
	g.e.Wait()
	if status, money := g.read(running); status != store.RunCompleted || money != 0.05 {
		t.Errorf("the running run ended %s on a budget of %v, want completed on 0.05", status, money)
	}
	if status, money := g.read(fresh); status != store.RunCompleted || money != 5 {
		t.Errorf("the new run ended %s on a budget of %v, want completed on the applied 5", status, money)
	}
}

// @obligation AC-91
// TestAC91ThroughServeAClosedLicenceRefusesAStoreAgentAndStopsItsRunningRun proves guard serve sets the store agents'
// licence admission and checkpoint: on an open licence a store agent runs; once its licence closes, its running run
// stops at the next checkpoint without reaching its second step, and a new run is refused with the plain next step.
func TestAC91ThroughServeAClosedLicenceRefusesAStoreAgentAndStopsItsRunningRun(t *testing.T) {
	g := newUnblockGuard(t)
	g.wire()
	if _, status, body := g.start(licence.Momo); status != http.StatusUnprocessableEntity ||
		!strings.Contains(body, "licence") {
		t.Fatalf("a store agent with no licence gave %d %s, want a 422 refusal", status, body)
	}
	g.licence(licence.AccountOpen, 2*time.Hour)
	running := g.started(licence.Momo)
	g.entered()
	g.licence(licence.AccountClosed, time.Hour)
	_, status, body := g.start(licence.Momo)
	if status != http.StatusUnprocessableEntity || strings.Contains(body, "momo.json") {
		t.Errorf("a store agent with a closed licence gave %d %s, want a plain 422 refusal", status, body)
	}
	g.held.letGo()
	g.e.Wait()
	if status, _ := g.read(running); status != store.RunStopped {
		t.Errorf("the running store agent run ended %s, want stopped at its checkpoint", status)
	}
	if calls := g.calls("second"); calls != 0 {
		t.Errorf("the stopped run reached its second step %d times", calls)
	}
}

// @obligation AC-91
// TestAC91ThroughServeACustomersOwnAgentNeverReadsALicence proves a customer's own agent runs whole with no licence
// folder at all and with the store agent's licence closed: it never reads a licence, at the start or a checkpoint.
func TestAC91ThroughServeACustomersOwnAgentNeverReadsALicence(t *testing.T) {
	g := newUnblockGuard(t)
	g.licences = filepath.Join(g.licences, "missing")
	g.wire()
	running := g.started(customerAgent)
	g.entered()
	if err := os.Mkdir(g.licences, 0o700); err != nil {
		t.Fatal(err)
	}
	g.licence(licence.AccountClosed, time.Hour)
	g.held.letGo()
	g.e.Wait()
	if status, _ := g.read(running); status != store.RunCompleted || g.calls("second") != 1 {
		t.Errorf("the customer's run ended %s after %d second steps, want completed", status, g.calls("second"))
	}
	if entries, _ := os.ReadDir(g.licences); len(entries) != 1 {
		t.Errorf("the licence folder holds %d files, want only the store agent's licence", len(entries))
	}
}

// @obligation AC-91
// TestAC91ThroughServeRunsMaxPerDayRefusesTheNextRunOfTheDayAcrossARestart proves guard serve counts the runs of an
// agent with an applied version per UTC day: past its runs.max_per_day the next run is refused with the plain code,
// a restart over the same folder does not reset the day, and another agent is not counted against it.
func TestAC91ThroughServeRunsMaxPerDayRefusesTheNextRunOfTheDayAcrossARestart(t *testing.T) {
	g := newUnblockGuard(t)
	g.held.letGo()
	g.licence(licence.AccountOpen, time.Hour)
	g.apply(customerAgent, 1, settingOf(settings.KeyRunsPerDay, "integer", "2"))
	g.wire()
	g.started(customerAgent)
	g.started(customerAgent)
	g.e.Wait()
	_, status, body := g.start(customerAgent)
	if status != http.StatusUnprocessableEntity || !strings.Contains(body, "2 runs for today") {
		t.Fatalf("the third run of the day gave %d %s, want refused", status, body)
	}
	g.wire()
	if _, status, body := g.start(customerAgent); status != http.StatusUnprocessableEntity {
		t.Fatalf("after a restart the third run of the day gave %d %s, want still refused", status, body)
	}
	g.started(licence.Momo)
	g.e.Wait()
	g.countedToday(customerAgent, 2)
	g.countedToday(licence.Momo, 0)
	given, err := plan.Decode(strings.NewReader(customerPlan))
	if err != nil {
		t.Fatal(err)
	}
	var refused *settings.DailyRefusal
	if _, err := g.e.Start(engine.StartRequest{Plan: given}); !errors.As(err, &refused) ||
		refused.Code != "runs-per-day-reached" || !errors.Is(err, engine.ErrRefused) {
		t.Errorf("the engine refused the run with %v, want the runs-per-day-reached code", err)
	}
}

// countedToday fails the test unless the connector folder counts want runs of the agent today.
func (g *unblockGuard) countedToday(agent string, want int64) {
	g.t.Helper()
	if count, err := (&settings.Daily{Dir: g.connector}).Count(agent, time.Now()); err != nil || count != want {
		g.t.Errorf("the day's count of %s is %d (%v), want %d", agent, count, err, want)
	}
}

// recordingDataAPI is a Data API endpoint that keeps each request body and refuses it.
func recordingDataAPI(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var bodies []string
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(raw))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"message":"refused by the test"}`)
	}))
	t.Cleanup(endpoint.Close)
	return endpoint, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, bodies...)
	}
}

// regionOnly is a dataapi connection that names its region and leaves the cluster, secret and database empty.
func regionOnly() *connections.Table {
	settings := baseSettings()
	for _, left := range []string{"resourceArn", "secretArn", "database"} {
		delete(settings, left)
	}
	return dataapiTable(settings)
}

// @obligation AC-91
// TestAC91TheDataAPIStoreReadsTheRunDatabaseSettings proves a dataapi store connection that leaves its cluster,
// secret and database empty reaches the run database the environment's attach named in the function's settings, and
// the setting names are the AWS driver's own.
func TestAC91TheDataAPIStoreReadsTheRunDatabaseSettings(t *testing.T) {
	if runDatabaseARNSetting != driver.SettingRunDatabaseARN || runDatabaseNameSetting != driver.SettingRunDatabaseName ||
		runDatabaseSecretARNSetting != driver.SettingRunDatabaseSecretARN {
		t.Fatal("the guard reads other run database settings than the AWS driver sets")
	}
	endpoint, asked := recordingDataAPI(t)
	s := dataapiServing(t, map[string]string{ //nolint:gosec // ARNs and a database name, no credential
		aws.EndpointKey:             endpoint.URL,
		runDatabaseARNSetting:       "arn:aws:rds:eu-west-1:111122223333:cluster:baori-prod",
		runDatabaseSecretARNSetting: "arn:aws:secretsmanager:eu-west-1:111122223333:secret:rds!cluster-1",
		runDatabaseNameSetting:      "baori",
	})
	_, err := openStore(context.Background(), s, regionOnly())
	if err == nil || strings.Contains(err.Error(), "needs resourceArn") {
		t.Fatalf("a connection leaving its settings to the function gave %v", err)
	}
	if bodies := asked(); len(bodies) == 0 || !strings.Contains(bodies[0], "cluster:baori-prod") ||
		!strings.Contains(bodies[0], "rds!cluster-1") || !strings.Contains(bodies[0], `"baori"`) {
		t.Fatalf("the Data API was asked %v, want the run database the settings name", bodies)
	}
}

// @obligation AC-91
// TestAC91ADataAPIStoreWithNoRunDatabaseNamesBothPlacesToSetIt proves a dataapi store connection that leaves its run
// database empty, on a function with no run database settings, is refused naming both places it can be set.
func TestAC91ADataAPIStoreWithNoRunDatabaseNamesBothPlacesToSetIt(t *testing.T) {
	_, err := openStore(context.Background(), dataapiServing(t, nil), regionOnly())
	if err == nil || !strings.Contains(err.Error(), runDatabaseARNSetting) ||
		!strings.Contains(err.Error(), "resourceArn") {
		t.Fatalf("a connection with neither its settings nor the function's gave %v", err)
	}
}
