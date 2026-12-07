package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const slowPlan = `{"plan":1,"agent":"slow","version":"1.0.0","steps":[{"id":"verify","kind":"tool","tool":"verify",` +
	`"access":"read","slow":true,"deadline":"1h","output":{"type":"object","required":["verified"],` +
	`"properties":{"verified":{"type":"boolean"}}}}]}`

const slowRoute = `{"kind":"http","address":"/slow","agent":"slow","file":"entries/agents.ts",` +
	`"auth":{"kind":"api-key"},"public":false}`

// guardProcess is the built guard binary, run as its own process on one project folder and one store file.
type guardProcess struct {
	t      *testing.T
	binary string
	worker string
	addr   string
}

func (g guardProcess) serve() *exec.Cmd {
	g.t.Helper()
	args := []string{"serve", "--addr", g.addr, "--worker", g.worker, "--console", "http://" + g.addr}
	cmd := exec.CommandContext(context.Background(), g.binary, args...) //nolint:gosec // the guard this test built
	cmd.Env = append(os.Environ(), "BAORI_STORE_POSTGRES_URL=")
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

// eventually asks again on a ticker until it holds, as a guard in another process is not in this test's bubble.
func eventually(holds func() bool) bool {
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for range 400 {
		if holds() {
			return true
		}
		<-tick.C
	}
	return false
}

func (g guardProcess) call(method, path, body string) (int, []byte) {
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

func (g guardProcess) runOnceAt(runID, status string) store.StepResult {
	g.t.Helper()
	var step store.StepResult
	at := eventually(func() bool {
		_, data := g.call(http.MethodGet, "/api/runs/"+runID, "")
		var read struct {
			Run   store.Run          `json:"run"`
			Steps []store.StepResult `json:"steps"`
		}
		if json.Unmarshal(data, &read) != nil || read.Run.Status != status || len(read.Steps) != 1 {
			return false
		}
		step = read.Steps[0]
		return true
	})
	if !at {
		g.t.Fatalf("run %s never became %s", runID, status)
	}
	return step
}

// streamedToTheEnd reads the run's event stream until the guard closes it, which it does once RUN_FINISHED is stored,
// so a test stops the guard only after the run's last event is on disk: the run reads completed a moment before it.
func (g guardProcess) streamedToTheEnd(runID string) {
	g.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+g.addr+"/api/runs/"+runID+"/events", nil)
	r.Header.Set("Authorization", "Bearer "+keys.DevKey)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		g.t.Fatalf("opening the event stream: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	read, err := io.ReadAll(resp.Body)
	if err != nil || !strings.Contains(string(read), events.TypeRunFinished) {
		g.t.Fatalf("the event stream ended without RUN_FINISHED (%v): %s", err, read)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func slowGuard(t *testing.T, tickets chan<- workerwire.Ticket) guardProcess {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "guard")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", binary, ".") //nolint:gosec // a temp path
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, said)
	}
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/slow.json", slowPlan)
	writeFile(t, ".baori/entries.json", routesOf(slowRoute))
	stub := workertest.New()
	var once sync.Once
	parks := func(_ context.Context, req workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
		once.Do(func() { tickets <- *req.Ticket })
		return workerwire.ExecuteResponse{Parked: true}, nil
	}
	stub.On("verify", workertest.Script{Execute: parks})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	return guardProcess{t: t, binary: binary, worker: worker.URL, addr: freeAddress(t)}
}

func stop(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func TestAC114ARunParkedOnASlowToolIsFinishedByAFreshGuardProcessFromItsTicket(t *testing.T) {
	tickets := make(chan workerwire.Ticket, 1)
	g := slowGuard(t, tickets)
	first := g.serve()
	code, data := g.call(http.MethodPost, "/api/runs", `{"agent":"slow"}`)
	var started struct {
		RunID string `json:"runId"`
	}
	if json.Unmarshal(data, &started) != nil || started.RunID == "" {
		t.Fatalf("starting the run gave %d %s", code, data)
	}
	parked := g.runOnceAt(started.RunID, store.RunWaiting)
	ticket := <-tickets
	if parked.Status != events.StatusWaiting || !strings.HasPrefix(ticket.URL, "http://"+g.addr+"/tickets/") {
		t.Fatalf("the run parked as %+v on %s", parked, ticket.URL)
	}
	stop(t, first)
	fresh := g.serve()
	defer stop(t, fresh)
	path := strings.TrimPrefix(ticket.URL, "http://"+g.addr)
	if code, data := g.call(http.MethodPost, path, `{"verified":true}`); code != http.StatusAccepted {
		t.Fatalf("the ticket answer gave %d %s", code, data)
	}
	done := g.runOnceAt(started.RunID, store.RunCompleted)
	if !done.Untrusted || fmt.Sprint(done.Output) != "map[verified:true]" {
		t.Fatalf("the slow step ended %+v", done)
	}
	g.streamedToTheEnd(started.RunID)
	_ = fresh.Process.Signal(os.Interrupt)
	_ = fresh.Wait()
	numberedOn(t, started.RunID)
}

func numberedOn(t *testing.T, runID string) {
	t.Helper()
	held, err := embedded.Open(context.Background(), embedded.DefaultPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	stream, err := held.Events(runID, 0)
	if err != nil || len(stream) < 4 {
		t.Fatalf("the run's events are %d (%v)", len(stream), err)
	}
	for i, event := range stream {
		if event.Seq != i+1 {
			t.Fatalf("event %d is numbered %d", i+1, event.Seq)
		}
	}
	if last := stream[len(stream)-1]; last.Type != events.TypeRunFinished {
		t.Fatalf("the last event is %s", last.Type)
	}
}
