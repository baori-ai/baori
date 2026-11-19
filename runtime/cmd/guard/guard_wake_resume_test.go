//go:build dockerproofs

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// workPlan is one ordinary tool step. Process one holds it in flight by blocking the worker, so the run is saved
// running with its lease held; when that process dies the lease lapses and a fresh process resumes the step.
const workPlan = `{"plan":1,"agent":"work","version":"1.0.0","steps":[{"id":"work","kind":"tool","tool":"do",` +
	`"access":"write"}]}`

const workRoute = `{"kind":"http","address":"/work","agent":"work","file":"entries/agents.ts",` +
	`"auth":{"kind":"api-key"},"public":false}`

// ebAnyOK is a fake AWS endpoint that answers every EventBridge Scheduler call with 200, so guard wake, which runs
// only under --wakes eventbridge, builds its driver and handles the delivered wake against the local endpoint.
func ebAnyOK() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.Body.Close()
		w.WriteHeader(http.StatusOK)
	}))
}

func ebEnv(dbURL, memKey, eb string) []string {
	return append(os.Environ(),
		"DB_URL="+dbURL, "BAORI_MEMORY_KEY="+memKey,
		"AWS_REGION=us-east-1", "AWS_ACCESS_KEY_ID=local", "AWS_SECRET_ACCESS_KEY=local",
		"BAORI_WAKES_GROUP=baori", "BAORI_WAKES_TARGET_ARN=arn:aws:scheduler:us-east-1:0:target/baori",
		"BAORI_WAKES_ROLE_ARN=arn:aws:iam::0:role/baori", "BAORI_DRIVERS_AWS_ENDPOINT="+eb)
}

func (g pgGuard) runWake(eb, payload string) (*exec.Cmd, string) {
	g.t.Helper()
	cmd := exec.CommandContext(context.Background(), g.binary, "wake", "--wake", payload, "--worker", g.worker) //nolint:gosec // the guard this test built
	cmd.Env = ebEnv(g.dbURL, g.memKey, eb)
	out, _ := cmd.CombinedOutput()
	return cmd, string(out)
}

func buildGuard(t *testing.T) string {
	t.Helper()
	binary := t.TempDir() + "/guard"
	build := exec.CommandContext(context.Background(), "go", "build", "-o", binary, ".") //nolint:gosec // a temp path
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, said)
	}
	return binary
}

// blockingGuard builds a guard whose one tool step blocks until released, against a fresh Postgres database, so a run
// can be held in flight and then resumed from its record by a fresh process once released and the lease lapses.
func blockingGuard(t *testing.T, admin string, released <-chan struct{}) pgGuard {
	t.Helper()
	binary := buildGuard(t)
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/work.json", workPlan)
	writeFile(t, ".baori/entries.json", routesOf(workRoute))
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", pgConnections)
	stub := workertest.New()
	stub.On("work", workertest.Script{
		Execute: func(context.Context, workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			<-released
			return workerwire.ExecuteResponse{Output: map[string]any{"done": true}}, nil
		},
	})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	return pgGuard{
		t: t, binary: binary, worker: worker.URL, addr: freeAddress(t),
		dbURL: freshPostgres(t, admin), memKey: freshSecret(),
	}
}

func statusInStore(t *testing.T, dbURL, runID string) string {
	t.Helper()
	s, err := postgres.Open(context.Background(), "read", dbURL, postgres.DefaultPool())
	if err != nil {
		t.Fatalf("reading the run: %v", err)
	}
	defer func() { _ = s.Close() }()
	run, _, _ := s.LoadRun(runID)
	return run.Status
}

func wakeAt() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// awaitLeaseLapsed polls until the dead process's run lease has lapsed, so a fresh guard wake can take it. It polls on
// a ticker rather than sleeping, within a bound a little past the lease Term.
func awaitLeaseLapsed(t *testing.T, dbURL, runID string) {
	t.Helper()
	s, err := postgres.Open(context.Background(), "lease", dbURL, postgres.DefaultPool())
	if err != nil {
		t.Fatalf("opening the store to watch the lease: %v", err)
	}
	defer func() { _ = s.Close() }()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	deadline := time.Now().Add(runlock.Term + 20*time.Second)
	for time.Now().Before(deadline) {
		if _, held, err := s.HeldLease(store.LeaseRun, runID, time.Now()); err == nil && !held {
			return
		}
		<-tick.C
	}
	t.Fatal("the run lease never lapsed")
}

// Proves AC-1.
// TestAC1AQueueMessageAndASchedulerWakeEachResumeAParkedRunInAFreshProcess proves the other two AC-1 wake sources: a
// fresh pid-distinct guard wake process, woken by the wake a queue message and an EventBridge Scheduler deliver,
// resumes a run from its record in Postgres and completes it. Each source drives its own run so one cannot mask another.
func TestAC1AQueueMessageAndASchedulerWakeEachResumeAParkedRunInAFreshProcess(t *testing.T) {
	admin := os.Getenv("BAORI_STORE_POSTGRES_URL")
	if os.Getenv(twoProcessEnv) == "" || admin == "" {
		t.Fatalf("the dockerproofs build needs %s and BAORI_STORE_POSTGRES_URL set (the docker compose layer)", twoProcessEnv)
	}
	payloads := map[string]string{
		"queue message":  `{"kind":"sweep","name":"sweep-daily","at":"` + wakeAt() + `"}`,
		"scheduler wake": `{"kind":"route","name":"route-resume","at":"` + wakeAt() + `"}`,
	}
	for _, source := range []string{"queue message", "scheduler wake"} {
		t.Run(source, func(t *testing.T) {
			released := make(chan struct{})
			t.Cleanup(func() {
				select {
				case <-released:
				default:
					close(released)
				}
			})
			guard := blockingGuard(t, admin, released)
			eb := ebAnyOK()
			t.Cleanup(eb.Close)
			first := guard.serve()
			_, started := guard.call(http.MethodPost, "/api/runs", `{"agent":"work"}`)
			runID := runIDOf(t, started)
			guard.at(runID, store.RunRunning)
			firstPid := first.Process.Pid
			_ = first.Process.Kill()
			_ = first.Wait()
			close(released)
			awaitLeaseLapsed(t, guard.dbURL, runID)
			woken, out := guard.runWake(eb.URL, payloads[source])
			if woken.ProcessState.ExitCode() != 0 {
				t.Fatalf("the %s guard wake exited %d:\n%s", source, woken.ProcessState.ExitCode(), out)
			}
			if woken.Process.Pid == firstPid {
				t.Fatalf("the %s woke in the same process %d", source, firstPid)
			}
			if got := statusInStore(t, guard.dbURL, runID); got != store.RunCompleted {
				t.Fatalf("the %s left the run %s, not completed:\n%s", source, got, out)
			}
		})
	}
}
