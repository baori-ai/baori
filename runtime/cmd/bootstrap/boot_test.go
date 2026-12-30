package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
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
		writePortFile(os.Getenv(keyPortFile), os.Getenv(helperPortKey))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// writePortFile writes the port as docker/runtime/worker.mjs does: into <file>.tmp, then a rename onto the file, so
// the boot never reads a file that is created but not yet written.
func writePortFile(file, port string) {
	_ = os.WriteFile(file+".tmp", []byte(port), 0o600) //nolint:gosec // the test's file
	_ = os.Rename(file+".tmp", file)                   //nolint:gosec // the test's file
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
		slicePolicy: "slices.json",
		workerBase:  worker.URL, tries: 2, pause: time.Millisecond,
	}
	return reaped(t, img), listener.Addr().String()
}

// reaped gives the image with every process it starts ended and waited for when the test ends, so a test leaves none
// behind. A process the test already waited for is only checked.
func reaped(t *testing.T, img image) image {
	t.Helper()
	img.started = func(cmd *exec.Cmd) {
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if err := syscall.Kill(cmd.Process.Pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("process %d of %v is still there: %v", cmd.Process.Pid, cmd.Args, err)
			}
		})
	}
	return img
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
		"--mode", modeLive, "--slice-policy", img.slicePolicy,
		"--wake", `{"kind":"sweep","name":"daily","at":"2026-11-24T03:00:00Z"}`, "--time-left", "1m30s",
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

// The control event goes to the guard's own command with the store flags serve has, what it prints is the answer, and a
// guard that refuses gives none.
//
// @obligation AC-85
func TestAC85AControlEventRunsTheGuardsOwnCommandOnTheImagesStore(t *testing.T) {
	log := &lockedLog{}
	serve := guardArgs(env(map[string]string{keyGuardMode: modeLive}), imageFiles(), loopbackGuard)
	event := []byte(`{"baori":"control"}`)
	args := controlArgs(serve, event)
	if !slices.Equal(args[:3], []string{"controls", "event", string(event)}) || lastValue(args, "--mode") != modeLive ||
		lastValue(args, "--store") == "" || slices.Contains(args, "--addr") {
		t.Fatalf("the guard is run with %v", args)
	}
	t.Setenv(helperKey, "args")
	answer, err := controller(log, os.Args[0], serve)(t.Context(), event)
	if err != nil || !strings.Contains(string(answer), "controls event "+string(event)) {
		t.Fatalf("the answer is %s, %v", answer, err)
	}
	t.Setenv(helperKey, "fail")
	if answer, err := controller(log, os.Args[0], serve)(t.Context(), event); err == nil || answer != nil {
		t.Fatalf("a guard that refused gave %s, %v", answer, err)
	}
}

// The guard's flags read left to right and the last one wins, so the image's slice policy comes after every flag a
// job passes on: serve, a scheduler's wake and a job's wake all run at the image's pace.
// @obligation AC-57
func TestAC57ServeAndWakeReadTheOneSlicePolicyOfTheImage(t *testing.T) {
	img := imageFiles()
	if img.slicePolicy != "/var/task/slice-policy.json" {
		t.Fatalf("the image's slice policy is %q", img.slicePolicy)
	}
	own := []string{"--slice-policy", "/tmp/mine.json"}
	img.extra = own
	serve := guardArgs(env(nil), img, serverGuard)
	wake := wakeArgs(serve, []byte("{}"), time.Minute)
	for name, args := range map[string][]string{passServe: serve, passWake: wake} {
		if got := lastValue(args, "--slice-policy"); got != img.slicePolicy {
			t.Errorf("%s reads the slice policy %q from %v", name, got, args)
		}
	}
	t.Setenv(helperKey, "args")
	stand, _ := standIns(t)
	log := &lockedLog{}
	code := pass(t.Context(), env(nil), stand, log, append([]string{passWake, jobDue}, own...), nil)
	if got := lastValue(strings.Fields(log.String()), "--slice-policy"); code != 0 || got != stand.slicePolicy {
		t.Errorf("a job's wake gave %d and reads the slice policy %q", code, got)
	}
}

// lastValue is the value of the last flag of this name.
func lastValue(args []string, name string) string {
	value := ""
	for i, arg := range args[:len(args)-1] {
		if arg == name {
			value = args[i+1]
		}
	}
	return value
}
