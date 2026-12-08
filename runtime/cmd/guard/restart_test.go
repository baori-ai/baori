package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	memorywire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/spend"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func liveServing(key string) serving {
	s := servingOn(embedded.DefaultPath)
	s.options.Mode = engine.ModeLive
	s.env = func(name string) string {
		if name == memoryrules.KeyEnv {
			return key
		}
		return ""
	}
	return s
}

func liveMemoryAfterStart(t *testing.T, key string) (kept, memorywire.Driver) {
	t.Helper()
	s := liveServing(key)
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	remembered, err := memoryOf(s)
	if err != nil || remembered.Driver == nil || remembered.Name != embedded.Name || remembered.Sealer == nil {
		t.Fatalf("live memory is %+v (%v)", remembered, err)
	}
	return opened, remembered.Driver
}

func TestAC16LiveModeRemembersACustomerAcrossAGuardRestart(t *testing.T) {
	inProject(t, "storage/\n")
	key := hex.EncodeToString([]byte(strings.Repeat("k", 32)))
	record := memorywire.Key{Tenant: "default", Memory: "customer-notes", SubjectKind: "customer", SubjectDigest: "d1"}
	opened, driver := liveMemoryAfterStart(t, key)
	fields := map[string]any{topicField: refundAgent}
	body := memorywire.Body{Fields: fields, Envelope: memorywire.Envelope{Written: time.Now()}}
	if _, err := driver.PutIfVersion(context.Background(), memorywire.Put{Key: record, Body: body}); err != nil {
		t.Fatalf("remember: %v", err)
	}
	_ = opened.Close()
	reopened, again := liveMemoryAfterStart(t, key)
	defer func() { _ = reopened.Close() }()
	got, found, err := again.Get(context.Background(), record)
	if err != nil || !found || got.Body.Fields[topicField] != refundAgent {
		t.Fatalf("after the restart the recall gave %+v found %v (%v)", got, found, err)
	}
	if matches, _ := filepath.Glob("storage/*key*"); len(matches) != 0 {
		t.Fatalf("a memory key file is under storage/: %v", matches)
	}
}

const (
	topicField  = "lastTopic"
	spendFile   = ".baori/spend.jsonl"
	deskKey     = "bk_desk"
	refundAgent = "refund"
)

func spentOneStep(t *testing.T, now time.Time) {
	t.Helper()
	book, err := spend.Open(spendFile, now, nil)
	if err != nil {
		t.Fatalf("spend: %v", err)
	}
	entry := store.SpendEntry{
		Format: store.SpendFormat, Kind: store.SpendStep, Agent: refundAgent, Month: "2026-11", At: now,
	}
	if err := errors.Join(book.Append(entry), book.Close()); err != nil {
		t.Fatalf("append: %v", err)
	}
}

func filesAfterRestart(t *testing.T, now time.Time) {
	t.Helper()
	found, ok, err := keys.NewStore(".baori/keys.json").Lookup(deskKey, now)
	if err != nil || !ok || found.Name != "desk" {
		t.Fatalf("after the restart the key gives %+v %v (%v)", found, ok, err)
	}
	who, ok, err := approvers.File{Path: ".baori/approvers.json"}.Lookup("slack", "U01SUPPORT1")
	if err != nil || !ok || who.Name != "sara" {
		t.Fatalf("after the restart the approver link gives %+v %v (%v)", who, ok, err)
	}
	again, err := spend.Open(spendFile, now, nil)
	if err != nil {
		t.Fatalf("reopen spend: %v", err)
	}
	defer func() { _ = again.Close() }()
	if total, err := again.Month(refundAgent, "2026-11"); err != nil || total.Steps != 1 {
		t.Fatalf("after the restart the spend total is %+v (%v)", total, err)
	}
}

func TestAC20AKeyAnApproverLinkAndSpendSurviveARestart(t *testing.T) {
	inProject(t, "storage/\n")
	keysJSON := fmt.Sprintf(`{"keys":[{"name":"desk","hash":%q,"permissions":["operator"]}]}`, keys.Hash(deskKey))
	writeFile(t, ".baori/keys.json", keysJSON)
	writeFile(t, ".baori/approvers.json",
		`{"format":1,"people":{"sara":{"roles":["support-lead"],"channels":{"slack":"U01SUPPORT1"}}}}`)
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	spentOneStep(t, now)
	filesAfterRestart(t, now)
}

// stoppingWorker is a worker whose first call of look holds until the guard calling it goes away, as a run in flight
// when the guard is stopped; every later call answers.
func stoppingWorker(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	entered := make(chan struct{})
	var calls atomic.Int32
	stub := workertest.New()
	stub.On("look", workertest.Script{
		Execute: func(ctx context.Context, _ workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			if calls.Add(1) > 1 {
				return workerwire.ExecuteResponse{Output: map[string]any{"seen": true}}, nil
			}
			close(entered)
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
			return workerwire.ExecuteResponse{}, ctx.Err()
		},
	})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	return worker.URL, entered
}

// @obligation AC-1103
func TestAC1103ACleanStopLeavesTheRunInFlightRunningWithItsLeaseFreedAndTheNextStartResumesIt(t *testing.T) {
	g := newWakeGuard(t, map[string]string{lookerAgent: lookPlan}, routesOf(lookRoute))
	runID := stoppedInFlight(g)
	g.kept(func(held store.Store) {
		left, _, _ := held.LoadRun(runID)
		if left.Status != store.RunRunning {
			t.Errorf("after a clean stop the run is %s, want running", left.Status)
		}
		if _, found, err := held.HeldLease(store.LeaseRun, runID, g.clock.Now()); found || err != nil {
			t.Errorf("after a clean stop the run's lease is still held (%v)", err)
		}
		expectNoEnd(t, held, runID)
	})
	s := g.serving()
	again, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	defer func() { _ = again.Close() }()
	defer e.Close()
	if err := startSlowTools(s, e, api); err != nil {
		t.Fatal(err)
	}
	e.Wait()
	resumed, _, _ := again.LoadRun(runID)
	if started := startedEvents(t, again, runID); resumed.Status != store.RunCompleted || started != 1 {
		t.Fatalf("the next start left the run %s with %d run.started events, want completed and one", resumed.Status,
			started)
	}
}

// stoppedInFlight starts a looker run on a worker that holds its first call, and stops the guard cleanly while the call
// is out, as serve does on SIGINT.
func stoppedInFlight(g *wakeGuard) string {
	g.t.Helper()
	url, entered := stoppingWorker(g.t)
	g.options.Worker = url
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	if err := startSlowTools(s, e, api); err != nil {
		g.t.Fatal(err)
	}
	w := apiPost(api.Handler(), "/api/runs", `{"agent":"`+lookerAgent+`"}`)
	var run struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &run); err != nil || run.RunID == "" {
		g.t.Fatalf("starting looker gave %d %s", w.Code, w.Body.String())
	}
	<-entered
	e.Close()
	return run.RunID
}

// startedEvents counts a run's run.started events.
func startedEvents(t *testing.T, held store.Store, runID string) int {
	t.Helper()
	stream, err := held.Events(runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	started := 0
	for _, event := range stream {
		if event.Type == events.TypeRunStarted {
			started++
		}
	}
	return started
}

// expectNoEnd holds that a run has neither a run.finished nor a run.error event.
func expectNoEnd(t *testing.T, held store.Store, runID string) {
	t.Helper()
	stream, err := held.Events(runID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range stream {
		if event.Type == events.TypeRunFinished || event.Type == events.TypeRunError {
			t.Errorf("a clean stop ended the run: %+v", event)
		}
	}
}
