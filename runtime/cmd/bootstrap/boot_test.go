package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

// helperKey makes this test binary stand in for the guard or the worker when the bootstrap starts it: it exits with
// the code the value names, so a test runs the real start and wait code without the image's files. With "port" it
// stands in for a worker started on port 0: it writes helperPortKey's value to the port file keyPortFile names, as a
// fresh worker does once the bootstrap removed the stale file, and exits.
const (
	helperKey     = "BAORI_BOOTSTRAP_TEST_HELPER"
	helperPortKey = "BAORI_BOOTSTRAP_TEST_PORT"
	keyGuardAddr  = "BAORI_GUARD_ADDR"
	serverUp      = "bootstrap: mode=server guard up=true, worker up=true (node v25.0.0)"
)

func TestMain(m *testing.M) {
	switch os.Getenv(helperKey) {
	case "exit":
		os.Exit(0)
	case "fail":
		os.Exit(3)
	case "args":
		_, _ = os.Stdout.WriteString("guard args: " + strings.Join(os.Args[1:], " ") + "\n")
		os.Exit(0)
	case "term":
		awaitTerm()
	case "port":
		_ = os.WriteFile(os.Getenv(keyPortFile), []byte(os.Getenv(helperPortKey)), 0o600) //nolint:gosec // the test's file
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// lockedLog is a log the started processes and the test can share.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// standIns gives an image whose guard and worker are this test binary, a port that answers for the guard and a worker
// that reports its Node version.
func standIns(t *testing.T) (image, string) {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "v25.0.0\n")
	}))
	t.Cleanup(worker.Close)
	img := image{
		guard: os.Args[0], node: os.Args[0], worker: "worker.mjs", plans: "plans", entries: "entries.json",
		workerBase: worker.URL, tries: 2, pause: time.Millisecond,
	}
	return img, listener.Addr().String()
}

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// @obligation AC-12
func TestAC12TheServerModeLogsBothUpAndLivesAsLongAsTheGuard(t *testing.T) {
	t.Setenv(helperKey, "exit")
	img, guardAddr := standIns(t)
	log := &lockedLog{}
	code := run(t.Context(), env(map[string]string{keyGuardAddr: guardAddr}), img, log)
	if code != 0 || !strings.Contains(log.String(), serverUp) {
		t.Fatalf("the server mode gave %d and logged %q", code, log.String())
	}
}

func TestAGuardThatFailsEndsTheServerModeWithAnError(t *testing.T) {
	t.Setenv(helperKey, "fail")
	img, guardAddr := standIns(t)
	log := &lockedLog{}
	if code := run(t.Context(), env(map[string]string{keyGuardAddr: guardAddr}), img, log); code != 1 ||
		!strings.Contains(log.String(), "the guard exited") {
		t.Fatalf("a failing guard gave %d and logged %q", code, log.String())
	}
}

func TestAGuardThatCannotStartEndsTheServerModeWithAnError(t *testing.T) {
	img, guardAddr := standIns(t)
	img.guard, img.node = "/no/such/guard", "/no/such/node"
	log := &lockedLog{}
	if code := run(t.Context(), env(map[string]string{keyGuardAddr: guardAddr}), img, log); code != 1 ||
		!strings.Contains(log.String(), "the guard did not start") {
		t.Fatalf("a guard that cannot start gave %d and logged %q", code, log.String())
	}
}

func TestUnderLambdaTheRuntimeAPILoopRunsUntilItsContextEnds(t *testing.T) {
	t.Setenv(helperKey, "exit")
	img, guardAddr := standIns(t)
	ctx, cancel := context.WithCancel(t.Context())
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		cancel()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(api.Close)
	log := &lockedLog{}
	values := map[string]string{lambdart.Key: strings.TrimPrefix(api.URL, "http://"), keyGuardAddr: guardAddr}
	if code := run(ctx, env(values), img, log); code != 1 ||
		!strings.Contains(log.String(), "bootstrap: mode=lambda guard up=true, worker up=true") ||
		!strings.Contains(log.String(), "the Runtime API loop ended") {
		t.Fatalf("the Lambda mode gave %d and logged %q", code, log.String())
	}
}

func TestAGuardAndWorkerThatNeverAnswerAreReportedDown(t *testing.T) {
	closed, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := closed.Addr().String()
	_ = closed.Close()
	img := image{workerBase: "http://" + address, tries: 2, pause: time.Millisecond}
	if img.waitTCP(t.Context(), address) {
		t.Fatal("a guard that never listened was reported up")
	}
	if _, up := img.waitWorker(t.Context()); up {
		t.Fatal("a worker that never listened was reported up")
	}
	if _, up := (image{workerBase: "bad\x7f", tries: 1}).waitWorker(t.Context()); up {
		t.Fatal("a worker that never listened was reported up")
	}
	if got := string(answer(false, false, "")); got != `{"guard":"down","worker":"down","node":"","answered":true}` {
		t.Fatalf("the fixed answer is %s", got)
	}
}

func TestTheGuardServesOnTheLoopbackUnderLambdaAndEverywhereAsAServer(t *testing.T) {
	none := env(nil)
	if guardAddr(none, true) != loopbackGuard || guardAddr(none, false) != serverGuard ||
		guardAddr(env(map[string]string{keyGuardAddr: elsewhereAddr}), false) != elsewhereAddr {
		t.Fatal("the guard address is not the documented one")
	}
	if probeAddr(serverGuard) != "127.0.0.1:4317" || probeAddr(":4317") != "127.0.0.1:4317" ||
		probeAddr(loopbackGuard) != loopbackGuard {
		t.Fatal("the probe does not dial the loopback")
	}
}

func TestOnlyANonLoopbackGuardIsAllowedRemoteCallersAndTheModeIsPassedOn(t *testing.T) {
	img := imageFiles()
	loopback := guardArgs(env(nil), img, loopbackGuard)
	if slices.Contains(loopback, "--allow-remote") || slices.Contains(loopback, "--mode") {
		t.Fatalf("the Lambda guard got %v", loopback)
	}
	server := guardArgs(env(map[string]string{keyGuardMode: "live"}), img, serverGuard)
	if !slices.Contains(server, "--allow-remote") || !slices.Contains(server, "live") ||
		!slices.Contains(server, "/var/task/plans") {
		t.Fatalf("the server guard got %v", server)
	}
}

// modeLive is the guard mode the wake command must carry over from serve.
const modeLive = "live"

// @obligation AC-26
// Covers AC-26
func TestAC26TheWakeCommandCarriesServesFlagsThePayloadAndTheTimeLeft(t *testing.T) {
	img := imageFiles()
	serve := guardArgs(env(map[string]string{keyGuardMode: modeLive}), img, serverGuard)
	got := wakeArgs(serve, []byte(`{"kind":"sweep","name":"daily","at":"2026-11-24T03:00:00Z"}`), 90*time.Second)
	want := []string{
		passWake, "--store", "memory", "--worker", img.workerBase, "--plans", img.plans, "--entries", img.entries,
		"--mode", modeLive, "--wake", `{"kind":"sweep","name":"daily","at":"2026-11-24T03:00:00Z"}`, "--time-left", "1m30s",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the wake command is %v, want %v", got, want)
	}
	if none := wakeArgs(serve, []byte("{}"), 0); slices.Contains(none, "--time-left") {
		t.Fatalf("a wake with no deadline got %v", none)
	}
}

func TestTheWakerRunsTheGuardsWakeCommandAndReportsAFailure(t *testing.T) {
	log := &lockedLog{}
	serve := guardArgs(env(nil), imageFiles(), loopbackGuard)
	t.Setenv(helperKey, "exit")
	if err := waker(log, os.Args[0], serve)(t.Context(), []byte("{}"), time.Minute); err != nil {
		t.Fatalf("a wake the guard handled gave %v", err)
	}
	t.Setenv(helperKey, "fail")
	if err := waker(log, os.Args[0], serve)(t.Context(), []byte("{}"), time.Minute); err == nil {
		t.Fatal("a wake the guard did not handle gave no error")
	}
}
