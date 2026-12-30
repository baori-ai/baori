package main

import (
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// elsewhereAddr is an address no test listens on.
const elsewhereAddr = "127.0.0.1:9"

// jobDue is the flag of a job that runs what is due.
const jobDue = "--due"

// keyGuardMode is the setting naming the guard's mode.
const keyGuardMode = "BAORI_GUARD_MODE"

// awaitTerm is the stand-in guard that waits for the stop signal and then exits cleanly, as guard wake does once it
// saved its run and armed the continue wake.
func awaitTerm() {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	<-stop
	os.Exit(0)
}

// @obligation AC-44
// @obligation AC-49
func TestAC44AJobsWakeArgumentsReachTheGuardWithTheImageFlagsBesideTheWorker(t *testing.T) {
	t.Setenv(helperKey, "args")
	img, _ := standIns(t)
	log := &lockedLog{}
	code := pass(t.Context(), env(map[string]string{keyGuardMode: modeLive}), img, log,
		[]string{passWake, jobDue}, nil)
	want := "guard args: wake --store memory --worker " + img.workerBase +
		" --plans plans --entries entries.json --mode live --due --slice-policy slices.json"
	if code != 0 || !strings.Contains(log.String(), want) ||
		!strings.Contains(log.String(), "bootstrap: mode=job worker up=true (node v25.0.0)") {
		t.Fatalf("the job wake gave %d and logged %q", code, log.String())
	}
}

// A job wake brings the worker up as a serve does: a bad console address or worker port stops it before the worker or
// the guard starts, naming the setting.
// @obligation AC-4
// @obligation AC-5
// @obligation AC-29
func TestAC29AJobWakeChecksTheConsoleAndWorkerPortBeforeAnythingStarts(t *testing.T) {
	t.Setenv(helperKey, "args")
	for key, bad := range map[string]string{keyConsole: "console.example.com", keyWorkerPort: "70000"} {
		img, _ := standIns(t)
		log := &lockedLog{}
		code := pass(t.Context(), env(map[string]string{key: bad}), img, log, []string{passWake}, nil)
		if code != exitRefused || !strings.Contains(log.String(), key) || strings.Contains(log.String(), "mode=job") {
			t.Fatalf("%s=%q gave %d and logged %q", key, bad, code, log.String())
		}
	}
}

func TestAJobWakeTheGuardRefusesEndsWithTheGuardsOwnExitCode(t *testing.T) {
	t.Setenv(helperKey, "fail")
	img, _ := standIns(t)
	if code := pass(t.Context(), env(nil), img, &lockedLog{}, []string{passWake, jobDue}, nil); code != 3 {
		t.Fatalf("a refused job wake gave %d", code)
	}
}

// @obligation AC-44
func TestAC44TheStopSignalAJobGetsIsHandedToTheGuardWake(t *testing.T) {
	t.Setenv(helperKey, "term")
	img, _ := standIns(t)
	stop := make(chan os.Signal, 1)
	stop <- syscall.SIGTERM
	log := &lockedLog{}
	code := pass(t.Context(), env(nil), img, log, []string{passWake, "--wake", "{}"}, stop)
	if !strings.Contains(log.String(), "bootstrap: passing the stop signal terminated to the guard") || code > 1 {
		t.Fatalf("the stop signal gave %d and logged %q", code, log.String())
	}
}

// The worker of the test above waits for a signal the bootstrap never sends it, as the container ends it: the test ends
// it, so no process outlives the run.
func TestTheWorkerOfAStoppedJobWakeIsGoneWhenItsTestEnds(t *testing.T) {
	t.Setenv(helperKey, "term")
	var ran []*exec.Cmd
	t.Run("a stopped job wake", func(t *testing.T) {
		img, _ := standIns(t)
		reap := img.started
		img.started = func(cmd *exec.Cmd) {
			ran = append(ran, cmd)
			reap(cmd)
		}
		stop := make(chan os.Signal, 1)
		stop <- syscall.SIGTERM
		_ = pass(t.Context(), env(nil), img, &lockedLog{}, []string{passWake}, stop)
	})
	if len(ran) != 1 || ran[0].ProcessState == nil {
		t.Fatalf("the worker was not waited for: %v", ran)
	}
}

func TestAJobWakeWhoseGuardCannotStartEndsWithAnError(t *testing.T) {
	img, _ := standIns(t)
	img.guard, img.node = "/no/such/guard", "/no/such/node"
	log := &lockedLog{}
	if code := pass(t.Context(), env(nil), img, log, []string{passWake}, nil); code != 1 ||
		!strings.Contains(log.String(), "starting /no/such/guard") {
		t.Fatalf("a guard that cannot start gave %d and logged %q", code, log.String())
	}
}

func TestAnArgumentThatIsNotAGuardCommandIsRefusedNamingTheOnesPassedOn(t *testing.T) {
	log := &lockedLog{}
	if code := pass(t.Context(), env(nil), imageFiles(), log, []string{"migrate"}, nil); code != exitRefused ||
		!strings.Contains(log.String(), "give wake or serve") {
		t.Fatalf("an unknown command gave %d and logged %q", code, log.String())
	}
}

func TestServeRunsTheServerModeEvenWhereARuntimeAPIIsSet(t *testing.T) {
	t.Setenv(helperKey, "exit")
	img, guardAddr := standIns(t)
	log := &lockedLog{}
	values := map[string]string{keyGuardAddr: guardAddr, keyRuntimeAPI: elsewhereAddr}
	if code := pass(t.Context(), env(values), img, log, []string{"serve", "--lanes", "4"}, nil); code != 0 ||
		!strings.Contains(log.String(), serverUp) {
		t.Fatalf("serve gave %d and logged %q", code, log.String())
	}
}

func TestFlagsGivenAfterServeReachGuardServe(t *testing.T) {
	img := imageFiles()
	img.extra = []string{"--lanes", "4"}
	if got := guardArgs(env(nil), img, serverGuard); !slices.Equal(got[len(got)-4:len(got)-2], img.extra) {
		t.Fatalf("guard serve got %v", got)
	}
}

func TestTheServerListensOnThePortTheCloudNamesAndTheLambdaLoopbackIgnoresIt(t *testing.T) {
	port := env(map[string]string{keyPort: "8080"})
	if guardAddr(port, false) != "0.0.0.0:8080" || guardAddr(port, true) != loopbackGuard {
		t.Fatalf("PORT gave %s as a server and %s under Lambda", guardAddr(port, false), guardAddr(port, true))
	}
}

func TestAGuardEndedBySignalExitsWithOne(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), helperKey+"=term")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Kill()
	if code := exitOf(cmd.Wait()); code != 1 {
		t.Fatalf("a killed guard gave %d", code)
	}
}
