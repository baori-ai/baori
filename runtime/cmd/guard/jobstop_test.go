package main

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/wakestest"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// heldPlan is one read step the worker holds in flight until the test lets it go.
const heldPlan = `{"plan":1,"agent":"held","version":"1.0.0","steps":[{"id":"look","kind":"tool","tool":"look",` +
	`"access":"read"}]}`

// jobGuard is a wake guard in a job execution whose one step is held in the worker: entered says the step is in
// flight, and release lets it answer.
type jobGuard struct {
	*wakeGuard
	entered chan struct{}
	release chan struct{}
	let     sync.Once
	stop    chan os.Signal
}

// letGo lets the held step answer, once.
func (g *jobGuard) letGo() {
	g.let.Do(func() { close(g.release) })
}

func newJobGuard(t *testing.T) *jobGuard {
	t.Helper()
	g := &jobGuard{
		wakeGuard: newWakeGuard(t, map[string]string{"held": heldPlan}, routesOf(scheduleRoute("held"))),
		entered:   make(chan struct{}), release: make(chan struct{}), stop: make(chan os.Signal, 1),
	}
	stub := workertest.New()
	stub.On("look", workertest.Script{
		Execute: func(context.Context, workerwire.ExecuteRequest) (workerwire.ExecuteResponse, error) {
			close(g.entered)
			<-g.release
			return workerwire.ExecuteResponse{Output: map[string]any{"seen": true}}, nil
		},
	})
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	t.Cleanup(g.letGo)
	g.options.Worker, g.options.TimeLeft = worker.URL, 30*time.Minute
	return g
}

// stoppedWake is what guard wake gave at the stop signal, the store it left open and what finishes the drives it left,
// once.
type stoppedWake struct {
	outcome string
	err     error
	held    store.Store
	finish  func()
}

// wakeUntilStopped runs guard wake for the route's wake and sends the stop signal once the step is in flight.
func (g *jobGuard) wakeUntilStopped() stoppedWake {
	g.t.Helper()
	s := g.serving()
	var got stoppedWake
	var once sync.Once
	s.stop = g.stop
	s.left = func(kept store.Store, f func()) { got.held, got.finish = kept, func() { once.Do(f) } }
	done := make(chan struct{})
	go func() {
		got.outcome, got.err = handleChecked(context.Background(), s, g.routeWake("held", slotAt(10)))
		close(done)
	}()
	<-g.entered
	g.stop <- syscall.SIGTERM
	<-done
	if got.finish != nil {
		g.t.Cleanup(func() {
			g.letGo()
			got.finish()
		})
	}
	return got
}

// continuesArmed are the continue wakes the recorder was asked to arm.
func (g *jobGuard) continuesArmed() []wakes.Wake {
	found := []wakes.Wake{}
	for _, call := range g.recorder.Of(wakestest.VerbOnce) {
		if strings.HasPrefix(call.Wake.Name, "continue-") {
			found = append(found, call.Wake)
		}
	}
	return found
}

// @obligation AC-44
// @obligation AC-49
func TestAC44ThroughGuardWakeAStopSignalMidStepArmsOneContinueWakeAndLetsTheRunGo(t *testing.T) {
	g := newJobGuard(t)
	g.clock.Set(slotAt(10))
	got := g.wakeUntilStopped()
	if got.outcome != outcomeContinued || got.err != nil || got.finish == nil {
		t.Fatalf("the stopped wake gave %s, %v", got.outcome, got.err)
	}
	continues := g.continuesArmed()
	if len(continues) != 1 || continues[0].At.Before(slotAt(10).Add(runlock.Term)) ||
		continues[0].At.After(g.clock.Now().Add(runlock.Term)) {
		t.Fatalf("the continue wakes armed are %+v, want one once the lease lapsed", continues)
	}
	runID := onlyRun(t, got.held, "held")
	if run, _, _ := got.held.LoadRun(runID); run.Status != store.RunRunning {
		t.Fatalf("the stopped run is %s, want it left running for the next execution", run.Status)
	}
	if _, leased, _ := got.held.HeldLease(store.LeaseRun, runID, slotAt(10)); leased {
		t.Fatal("the stopped run's lease was kept")
	}
	if !strings.Contains(g.logs.String(), `"outcome":"continued"`) {
		t.Errorf("the guard log is %s", g.logs.String())
	}
}

// @obligation AC-44
func TestAC44AStepInFlightAtTheStopSignalKeepsItsResultWhenItAnswersBeforeTheProcessEnds(t *testing.T) {
	g := newJobGuard(t)
	g.clock.Set(slotAt(10))
	got := g.wakeUntilStopped()
	runID := onlyRun(t, got.held, "held")
	g.letGo()
	got.finish()
	g.kept(func(held store.Store) {
		run, steps, _ := held.LoadRun(runID)
		if run.Status != store.RunCompleted || len(steps) != 1 || steps[0].Path != "look" || steps[0].Output == nil {
			t.Errorf("after the step answered the run is %s with %+v", run.Status, steps)
		}
	})
}

// onlyRun is the id of the one run of an agent.
func onlyRun(t *testing.T, held store.Store, agent string) string {
	t.Helper()
	runs, _ := held.Runs("")
	for _, run := range runs {
		if run.Agent == agent {
			return run.ID
		}
	}
	t.Fatalf("no run of %s: %+v", agent, runs)
	return ""
}

func TestAWakeWithNoStopSignalWiredRunsAsGuardWakeAlwaysDid(t *testing.T) {
	g := newJobGuard(t)
	g.letGo()
	if outcome, err := g.wake(g.routeWake("held", slotAt(10)), slotAt(10)); outcome != wakes.OutcomeStarted || err != nil {
		t.Fatalf("a wake with no stop signal gave %s, %v", outcome, err)
	}
}

func TestTheContinueWakeIsArmedAfterTheRunTheWakeIsOf(t *testing.T) {
	branch, _ := wakes.ForBranch(wakes.BranchKey{Run: "run_b", Group: "g", Branch: 1}, slotAt(9))
	deadline, _ := wakes.ForWaitDeadline(wakes.StepKey{Run: "run_w", Path: "p", Attempt: 1}, slotAt(9))
	cases := map[string]wakes.Wake{
		"run_b": branch, "run_w": deadline, "run_d": wakes.DeliveryWake("run_d", 1, slotAt(9)),
		"run_c": wakes.ForCheckBack("run_c", "p", 1, slotAt(9)), wakes.DailyName: {Name: wakes.DailyName},
		keyedwire.DueRun: {},
	}
	for want, wake := range cases {
		if got := keyedwire.RunOfWake(wake); got != want {
			t.Errorf("the wake %s is of %s, want %s", wake.Name, got, want)
		}
	}
}

func TestOnlyACloudInstallListensForTheJobStopSignal(t *testing.T) {
	if stop, unwire := keyedwire.JobStop(func(string) string { return "" }); stop != nil {
		unwire()
		t.Fatal("a guard off the clouds listens for the stop signal")
	}
	stop, unwire := keyedwire.JobStop(func(string) string { return keyedwire.TargetAzure })
	defer unwire()
	if stop == nil {
		t.Fatal("a guard on Azure does not listen for the stop signal")
	}
}

func TestAStopWithNoStoreKeptHasNoLeaseToLetGo(t *testing.T) {
	if err := freeLease(serving{})(t.Context(), "run_1"); err != nil {
		t.Fatalf("a guard with no store gave %v", err)
	}
}
