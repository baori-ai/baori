package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC) }

func (fixedClock) Sleep(context.Context, time.Duration) error { return nil }

func inProject(t *testing.T, ignore string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if ignore != "" {
		if err := os.WriteFile(".gitignore", []byte(ignore), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	return dir
}

func servingOn(path string) serving {
	return serving{
		options: serveOptions{Store: path, StoreConfig: ".baori/store.json", Connections: ".baori/connections.json"},
		logger:  slog.New(slog.DiscardHandler), clock: fixedClock{}, env: func(string) string { return "" },
	}
}

func TestAC26AStoreFolderNotInGitignoreIsRefusedWithTheFix(t *testing.T) {
	inProject(t, "node_modules/\n")
	s := servingOn(embedded.DefaultPath)
	_, err := startStore(context.Background(), &s)
	if err == nil || !strings.Contains(err.Error(), "add the line storage/ to .gitignore") {
		t.Fatalf("a store folder not ignored gave %v", err)
	}
	if _, statErr := os.Stat(embedded.DefaultPath); !os.IsNotExist(statErr) {
		t.Fatalf("the refused store was created (%v)", statErr)
	}
}

func TestAC7AnEmptyStoreIsRefusedWithASentenceRatherThanKeptInMemory(t *testing.T) {
	inProject(t, "storage/\n")
	s := servingOn("")
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), "--store is empty") {
		t.Fatalf("an empty store gave %v", err)
	}
}

func TestAC12AFirstStartCreatesTheStoreFileAtTheCurrentVersion(t *testing.T) {
	inProject(t, "/storage/\n")
	s := servingOn(embedded.DefaultPath)
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	held, _ := opened.Store.(*embedded.Store)
	version, err := held.Version(context.Background())
	if err != nil || version != held.Current() || s.kept == nil || opened.kind != embedded.Name {
		t.Fatalf("the first start made version %d (%v)", version, err)
	}
}

const lookPlan = `{"plan":1,"agent":"looker","version":"1.0.0","steps":[{"id":"look","kind":"tool","tool":"look",` +
	`"access":"read"}]}`

const lookRoute = `{"kind":"http","address":"/looker","agent":"looker","file":"entries/agents.ts",` +
	`"auth":{"kind":"api-key"},"public":false}`

func TestAC119ARunFoundRunningAtStartIsResumedFromItsRecordNotInterrupted(t *testing.T) {
	g := newWakeGuard(t, map[string]string{"looker": lookPlan}, routesOf(lookRoute))
	done := g.startRun("looker")
	s := g.serving()
	first, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	record, _, _ := first.LoadRun(done)
	for id, status := range map[string]string{"running": store.RunRunning, "waiting": store.RunWaiting} {
		left := record
		left.ID, left.Status, left.Reason = id, status, ""
		if err := first.CreateRun(left); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	_ = first.Close()
	s = g.serving()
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
	checkResumed(t, again)
}

func checkResumed(t *testing.T, again kept) {
	t.Helper()
	run, _, _ := again.LoadRun("running")
	stream, _ := again.Events("running", 0)
	if run.Status != store.RunCompleted || run.Reason == store.ReasonInterrupted {
		t.Fatalf("the run found running is %+v", run)
	}
	for _, event := range stream {
		if event.Code == store.ReasonInterrupted {
			t.Fatalf("the resumed run was shown interrupted: %+v", event)
		}
	}
	if waiting, _, _ := again.LoadRun("waiting"); waiting.Status != store.RunWaiting {
		t.Fatalf("a run waiting on a person became %s", waiting.Status)
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestAC23AStoreConfigNamingNoPostgresConnectionStopsWithASentence(t *testing.T) {
	cases := map[string]struct{ config, connections, want string }{
		"unreadable config": {`{"store": 2}`, `{"format":1,"connections":{}}`, "not a store config"},
		"missing connection": {
			`{"store":1,"connection":"db"}`, `{"format":1,"connections":{}}`,
			"not a postgres connection",
		},
		"no url set": {`{"store":1,"connection":"db"}`, `{"format":1,"connections":{"db":{"driver":"postgres",` +
			`"settings":{},"env":[{"setting":"url","key":"DB_URL","fallback":false}]}}}`, "it is not set"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			inProject(t, "storage/\n")
			writeFile(t, ".baori/store.json", tc.config)
			writeFile(t, ".baori/connections.json", tc.connections)
			s := servingOn(embedded.DefaultPath)
			if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func storeLineIn(t *testing.T, args ...string) storeLine {
	t.Helper()
	var out bytes.Buffer
	if err := runStore(context.Background(), args, &out, func(string) string { return "" }); err != nil {
		t.Fatalf("guard store: %v", err)
	}
	var line storeLine
	if err := json.Unmarshal(out.Bytes(), &line); err != nil || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("guard store printed %q (%v)", out.String(), err)
	}
	return line
}

func TestAC15GuardStorePrintsOneJSONLineForDoctor(t *testing.T) {
	inProject(t, "storage/\n")
	if line := storeLineIn(t); line.Kind != embedded.Name || line.At != embedded.DefaultPath || !line.OK {
		t.Fatalf("a missing file prints %+v", line)
	}
	s := servingOn(embedded.DefaultPath)
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	if line := storeLineIn(t); !line.OK || line.Version == 0 || line.Version != line.Current {
		t.Fatalf("a healthy file prints %+v", line)
	}
}

func TestAC15GuardStorePrintsTheMemoryAndPostgresStores(t *testing.T) {
	inProject(t, "storage/\n")
	if line := storeLineIn(t, "--store=memory"); line.Kind != storeMemory || !line.OK {
		t.Fatalf("the memory store prints %+v", line)
	}
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	if line := storeLineIn(t); line.Kind != "postgres" || line.At != "db" || line.OK || line.Reason == "" {
		t.Fatalf("a postgres store with no connection prints %+v", line)
	}
	if err := runStore(context.Background(), []string{"--unknown"}, &bytes.Buffer{}, nil); err == nil {
		t.Fatalf("an unknown flag gave no error")
	}
}

func TestAC43AC44GuardStoreSaysWhichDriversItGivesAndWhySearchByMeaningIsOff(t *testing.T) {
	inProject(t, "storage/\n")
	if line := storeLineIn(t, "--store=memory"); line.Memory.Durable || line.Knowledge.MeaningOff != noKeeping {
		t.Fatalf("the memory store prints %+v %+v", line.Memory, line.Knowledge)
	}
	if line := storeLineIn(t); !line.Memory.Durable || line.Knowledge.Meaning ||
		line.Knowledge.MeaningOff != sqlstore.WordsOnly {
		t.Fatalf("the embedded store prints %+v %+v", line.Memory, line.Knowledge)
	}
}

func TestAC43AnUnreachablePostgresStoreSaysWhyMeaningIsOffAndNeverPrintsItsAddress(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", `{"format":1,"connections":{"db":{"driver":"postgres",`+
		`"settings":{},"env":[{"setting":"url","key":"DB_URL","fallback":false}]}}}`)
	//nolint:gosec // a canary, not a credential
	secret := "postgres://baori:canary-password@127.0.0.1:1/shop?sslmode=disable&connect_timeout=1"
	var out bytes.Buffer
	if err := runStore(context.Background(), nil, &out, func(string) string { return secret }); err != nil {
		t.Fatalf("guard store: %v", err)
	}
	var line storeLine
	if err := json.Unmarshal(out.Bytes(), &line); err != nil {
		t.Fatalf("reading the line: %v", err)
	}
	if line.OK || line.Knowledge.Meaning || line.Knowledge.MeaningOff != unreached || !line.Memory.Durable {
		t.Fatalf("an unreachable postgres store prints %+v", line)
	}
	if strings.Contains(out.String(), "canary-password") || strings.Contains(out.String(), "127.0.0.1") {
		t.Fatalf("guard store printed the connection string: %s", out.String())
	}
}

func TestTD01M75WA8BMAc30AGuardWithNoDurableStoreWarnsOnceAtStart(t *testing.T) {
	inProject(t, "storage/\n")
	for chosen, warnings := range map[string]int{storeMemory: 1, embedded.DefaultPath: 0} {
		var logged bytes.Buffer
		s := servingOn(chosen)
		s.logger = slog.New(slog.NewTextHandler(&logged, nil))
		opened, err := startStore(context.Background(), &s)
		if err != nil {
			t.Fatalf("%s: start: %v", chosen, err)
		}
		_ = opened.Close()
		got := strings.Count(logged.String(), "neither shared with another guard nor kept across a restart")
		if got != warnings {
			t.Errorf("%s: got %d warnings in %q, want %d", chosen, got, logged.String(), warnings)
		}
	}
}

// lookerAgent is the agent of lookPlan, and leftRunning the run a guard that died left running.
const lookerAgent, leftRunning = "looker", "left-running"

// @obligation AC-1101
func TestAC1101ARunLeftRunningByAGuardStartedAgainInsideTheLeaseResumesOnceTheLeaseLapses(t *testing.T) {
	g := newWakeGuard(t, map[string]string{lookerAgent: lookPlan}, routesOf(lookRoute))
	died := leftByADeadGuard(g, 2*time.Second)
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
	sweepAt := func(after time.Duration) string {
		g.clock.Set(died.Add(after))
		if err := e.ExpireDue(); err != nil {
			t.Fatal(err)
		}
		e.Wait()
		run, _, _ := again.LoadRun(leftRunning)
		return run.Status
	}
	if got := sweepAt(0); got != store.RunRunning {
		t.Fatalf("inside the lease the run is %s, want running", got)
	}
	if got := sweepAt(3 * time.Second); got != store.RunRunning {
		t.Fatalf("a sweep sooner than a third of the lease term resumed the run: %s", got)
	}
	if got := sweepAt(runlock.Term/3 + time.Second); got != store.RunCompleted {
		t.Fatalf("a third of the lease term after the start the run is %s, want completed", got)
	}
}

// leftByADeadGuard records a run left running by a guard that died with its lease standing for the given while, and
// gives when it died.
func leftByADeadGuard(g *wakeGuard, lease time.Duration) time.Time {
	g.t.Helper()
	done := g.startRun(lookerAgent)
	s := g.serving()
	first, err := startStore(context.Background(), &s)
	if err != nil {
		g.t.Fatalf("start: %v", err)
	}
	defer func() { _ = first.Close() }()
	record, _, _ := first.LoadRun(done)
	record.ID, record.Status, record.Reason = leftRunning, store.RunRunning, ""
	if err := first.CreateRun(record); err != nil {
		g.t.Fatalf("create: %v", err)
	}
	died := g.clock.Now()
	held := store.Lease{Scope: store.LeaseRun, Key: leftRunning, Holder: "guard_dead", Until: died.Add(lease)}
	if _, taken, err := first.TakeLease(held, died); err != nil || !taken {
		g.t.Fatalf("the dead guard's lease: %v %v", taken, err)
	}
	return died
}
