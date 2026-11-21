//go:build dockerproofs

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// twoProcessEnv opts a machine into the two-process resume proof; the section 11.2 docker compose layer sets it along
// with BAORI_STORE_POSTGRES_URL, so the default go test stays hermetic and skips this cleanly.
const twoProcessEnv = "BAORI_TEST_TWO_PROCESS"

const pgConnections = `{"format":1,"connections":{"db":{"driver":"postgres","settings":{},` +
	`"env":[{"setting":"url","key":"DB_URL","fallback":false}]}}}`

// pgGuard is the built guard run as its own OS process against a fresh Postgres database in Docker.
type pgGuard struct {
	t      *testing.T
	binary string
	worker string
	addr   string
	dbURL  string
	memKey string
}

func (g pgGuard) serve() *exec.Cmd {
	g.t.Helper()
	args := []string{"serve", "--addr", g.addr, "--worker", g.worker, "--console", "http://" + g.addr}
	cmd := exec.CommandContext(context.Background(), g.binary, args...) //nolint:gosec // the guard this test built
	cmd.Env = append(os.Environ(), "DB_URL="+g.dbURL, "BAORI_MEMORY_KEY="+g.memKey)
	logged, err := cmd.StderrPipe()
	if err != nil {
		g.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		g.t.Fatal(err)
	}
	lines := bufio.NewScanner(logged)
	for lines.Scan() {
		if strings.Contains(lines.Text(), "the guard is serving") {
			go func() { _, _ = io.Copy(io.Discard, logged) }()
			return cmd
		}
	}
	g.t.Fatal("the guard process never served")
	return nil
}

func (g pgGuard) call(method, path, body string) (int, []byte) {
	r, _ := http.NewRequestWithContext(context.Background(), method, "http://"+g.addr+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	r.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, nil
	}
	defer func() { _ = resp.Body.Close() }()
	var data json.RawMessage
	_ = json.NewDecoder(resp.Body).Decode(&data)
	return resp.StatusCode, data
}

func (g pgGuard) at(runID, status string) {
	g.t.Helper()
	if !eventually(func() bool {
		_, data := g.call(http.MethodGet, "/api/runs/"+runID, "")
		var read struct {
			Run store.Run `json:"run"`
		}
		return json.Unmarshal(data, &read) == nil && read.Run.Status == status
	}) {
		g.t.Fatalf("run %s never became %s", runID, status)
	}
}

// letGo waits until the guard has freed the run's lease in the store, the sign that it has let go of the parked run.
// A guard stopped before then leaves its lease standing, and the next guard may drive the run only once its term
// lapses, so stopping on the waiting status alone races the store.
func (g pgGuard) letGo(runID string) {
	g.t.Helper()
	db, err := sql.Open("pgx", g.dbURL)
	if err != nil {
		g.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if !eventually(func() bool {
		held := 1
		err := db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM leases WHERE scope = $1 AND lkey = $2`,
			store.LeaseRun, runID).Scan(&held)
		return err == nil && held == 0
	}) {
		g.t.Fatalf("the guard never let go of run %s", runID)
	}
}

// freshPostgres makes an isolated database on the engine the admin url names and drops it after the test.
func freshPostgres(t *testing.T, admin string) string {
	t.Helper()
	db, err := sql.Open("pgx", admin)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	name := "tp_" + hex.EncodeToString(raw)
	if _, err := db.Exec(`CREATE DATABASE ` + name); err != nil {
		t.Fatalf("creating the test database: %v", err)
	}
	t.Cleanup(func() {
		drop, _ := sql.Open("pgx", admin)
		defer func() { _ = drop.Close() }()
		_, _ = drop.Exec(`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`)
	})
	parts := strings.SplitN(admin, "?", 2)
	base := parts[0][:strings.LastIndex(parts[0], "/")+1] + name
	if len(parts) == 2 {
		return base + "?" + parts[1]
	}
	return base
}

func pgSlowGuard(t *testing.T, dbURL string, tickets chan<- workerwire.Ticket) pgGuard {
	t.Helper()
	binary := buildGuard(t)
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/slow.json", slowPlan)
	writeFile(t, ".baori/entries.json", routesOf(slowRoute))
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", pgConnections)
	stub := workertest.New()
	var once sync.Once
	parks := func(_ context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
		once.Do(func() { tickets <- *req.Ticket })
		return workerwire.ExecuteResponse{Parked: true}, nil
	}
	stub.On("verify", workertest.Script{Execute: parks})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	return pgGuard{t: t, binary: binary, worker: worker.URL, addr: freeAddress(t), dbURL: dbURL, memKey: freshSecret()}
}

// Proves AC-1.
// TestAC1AParkedRunIsResumedByAFreshPidDistinctProcess proves pass mark 1: a run parks on a slow tool and its process
// exits once it has let go of the run, then a fresh pid-distinct process resumes it from its record in the Run
// database in Postgres and completes it when the resume ticket is answered from outside. Two runs are driven so a
// second process never shares the first pid.
func TestAC1AParkedRunIsResumedByAFreshPidDistinctProcess(t *testing.T) {
	admin := os.Getenv("BAORI_STORE_POSTGRES_URL")
	if os.Getenv(twoProcessEnv) == "" || admin == "" {
		t.Fatalf("the dockerproofs build needs %s and BAORI_STORE_POSTGRES_URL set (the docker compose layer)", twoProcessEnv)
	}
	tickets := make(chan workerwire.Ticket, 1)
	guard := pgSlowGuard(t, freshPostgres(t, admin), tickets)
	first := guard.serve()
	_, started := guard.call(http.MethodPost, "/api/runs", `{"agent":"slow"}`)
	runID := runIDOf(t, started)
	guard.at(runID, store.RunWaiting)
	ticket := <-tickets
	guard.letGo(runID)
	firstPid := first.Process.Pid
	stop(t, first)
	second := guard.serve()
	defer stop(t, second)
	if second.Process.Pid == firstPid {
		t.Fatalf("the fresh guard shares pid %d with the exited one", firstPid)
	}
	path := strings.TrimPrefix(ticket.URL, "http://"+guard.addr)
	if code, data := guard.call(http.MethodPost, path, `{"verified":true}`); code != http.StatusAccepted {
		t.Fatalf("answering the resume ticket gave %d %s", code, data)
	}
	guard.at(runID, store.RunCompleted)
}

func runIDOf(t *testing.T, started []byte) string {
	t.Helper()
	var read struct {
		RunID string `json:"runId"`
	}
	if json.Unmarshal(started, &read) != nil || read.RunID == "" {
		t.Fatalf("the slow run did not start: %s", started)
	}
	return read.RunID
}
