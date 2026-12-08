package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/deliverywire"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// deliverPlan is one ordinary tool step, and deliverRoute its http route behind an api key.
const (
	deliverPlan = `{"plan":1,"agent":"work","version":"1.0.0","steps":[{"id":"work","kind":"tool","tool":"do",` +
		`"access":"write"}]}`
	deliverRoute = `{"kind":"http","address":"/work","agent":"work","file":"entries/agents.ts",` +
		`"auth":{"kind":"api-key"},"public":false}`
)

// hooksDeclared is the work route with one declared delivery address, hooks, whose secret is HOOKS_SECRET.
const hooksDeclared = `{"entries":1,"routes":[` + deliverRoute + `],` +
	`"deliveries":{"hooks":{"url":"https://hooks.example.test/baori","secret":"HOOKS_SECRET"}}}`

// deliveryCaller is the address of a caller on the guard's own machine.
const deliveryCaller = "127.0.0.1:5001"

// syntheticSecret is a made-up delivery secret; no real secret is ever used in a test.
const syntheticSecret = "synthetic-delivery-secret"

// deliveryGuard is a wake guard over the work agent whose entries declare hooks, with its secret set by name.
func deliveryGuard(t *testing.T) *wakeGuard {
	t.Helper()
	g := newWakeGuard(t, map[string]string{"work": deliverPlan}, hooksDeclared)
	g.env = func(name string) string {
		if name == "HOOKS_SECRET" {
			return syntheticSecret
		}
		return ""
	}
	return g
}

// startDelivering wires the guard as serve does and starts a run of work through POST /api/runs naming hooks in
// Baori-Deliver-To, then waits until the run is at rest.
func (g *wakeGuard) startDelivering() string {
	g.t.Helper()
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/runs",
		strings.NewReader(`{"agent":"work"}`))
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(server.DeliverToHeader, "hooks")
	r.RemoteAddr, r.Host = deliveryCaller, guardHost
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, r)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &run); err != nil || run.RunID == "" {
		g.t.Fatalf("starting work with a delivery gave %d %s", w.Code, w.Body.String())
	}
	e.Wait()
	return run.RunID
}

// runAt reads a run as the guard left it.
func (g *wakeGuard) runAt(runID string) store.Run {
	var run store.Run
	g.kept(func(held store.Store) { run, _, _ = held.LoadRun(runID) })
	return run
}

// @obligation AC-20
func TestAC20ThroughTheServeWiringARunThatPicksADeclaredAddressArmsItsFirstDeliveryWakeAtRunEnd(t *testing.T) {
	g := deliveryGuard(t)
	runID := g.startDelivering()
	wake := g.armed(wakes.DeliverPrefix + runID + "-")
	if wake.Name != wakes.DeliveryWake(runID, 1, wake.At).Name {
		t.Fatalf("the first delivery wake is %+v", wake)
	}
	run := g.runAt(runID)
	if run.Delivery == nil || run.Delivery.Address != "hooks" || run.Delivery.State != store.DeliveryPending ||
		run.Delivery.Attempts != 1 || run.Delivery.ID != store.DeliveryID(runID, "hooks") {
		t.Fatalf("the run %s ended %s with delivery %+v", runID, run.Status, run.Delivery)
	}
	if strings.Contains(g.logs.String(), syntheticSecret) {
		t.Error("the guard log holds the delivery secret")
	}
}

// @obligation AC-24
func TestAC24GuardWakeRunsTheKeyedDeliverHandlerAndARemovedDeclarationStopsWithARecordedFailure(t *testing.T) {
	g := deliveryGuard(t)
	runID := g.startDelivering()
	wake := g.armed(wakes.DeliverPrefix + runID + "-")
	writeFile(t, ".baori/entries.json", routesOf(deliverRoute))
	if outcome, err := g.wake(wake, wake.At); outcome != wakes.OutcomeSwept || err != nil {
		t.Fatalf("guard wake gave %s %v", outcome, err)
	}
	run := g.runAt(runID)
	if run.Delivery == nil || run.Delivery.State != store.DeliveryFailed ||
		!strings.Contains(run.Delivery.LastFailure, "hooks") {
		t.Fatalf("after the wake the delivery is %+v", run.Delivery)
	}
	if again, err := g.wake(wake, wake.At); again != wakes.OutcomeSwept || err != nil {
		t.Fatalf("a duplicate wake gave %s %v", again, err)
	}
	if after := g.runAt(runID); after.Delivery == nil || *after.Delivery != *run.Delivery {
		t.Errorf("a duplicate wake moved the delivery from %+v to %+v", run.Delivery, after.Delivery)
	}
}

func TestAC25GuardStartRefusesADeclaredAddressWhoseSecretIsNotSetAndNamesNoValue(t *testing.T) {
	g := newWakeGuard(t, map[string]string{"work": deliverPlan}, hooksDeclared)
	s := g.serving()
	opened, e, _, err := start(context.Background(), &s)
	if err == nil {
		_ = opened.Close()
		e.Close()
		t.Fatal("the guard started with the secret of hooks unset")
	}
	if !strings.Contains(err.Error(), "HOOKS_SECRET") || !strings.Contains(err.Error(), "hooks") {
		t.Errorf("the refusal is %v", err)
	}
}

func TestAC25AGuardOnWakesInsideSaysOnceThatDeclaredDeliveriesAreNotSentAndArmsNothing(t *testing.T) {
	g := deliveryGuard(t)
	g.options.Wakes = wakesInside
	g.recorder = nil
	s := g.serving()
	opened, e, _, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	if strings.Count(g.logs.String(), deliverywire.NotArmed) != 1 {
		t.Errorf("the guard log is %s", g.logs.String())
	}
}
