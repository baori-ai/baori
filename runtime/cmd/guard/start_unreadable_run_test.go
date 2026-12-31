package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	leadAsks = `{"plan":1,"agent":"looker","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
		`"approvers":["lead"],"via":{"email":true}}]}`
	unreadableRun = "of-a-newer-release"
	answeredRun   = "answered"
	leadRole      = "lead"
)

// asksIn records a run that waits at an approval past its deadline, under the plan given.
func asksIn(t *testing.T, held store.Store, runID, itsPlan string) {
	t.Helper()
	run := store.Run{ID: runID, Agent: lookerAgent, Status: store.RunWaiting, Plan: []byte(itsPlan)}
	if err := held.CreateRun(run); err != nil {
		t.Fatal(err)
	}
	asked := store.StepResult{Path: "ask", Status: events.StatusWaiting, Attempt: 1}
	if err := held.SaveStep(runID, "ask", asked); err != nil {
		t.Fatal(err)
	}
	if err := held.CreateApproval(store.Approval{
		ID: "ap-" + runID, RunID: runID, Path: "ask", Status: store.ApprovalPending, Approvers: []string{leadRole},
		ExpiresAt: time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	if _, moved, err := held.ExpireApproval("ap-"+runID, time.Now()); err != nil || !moved {
		t.Fatalf("the approval did not expire: %v %v", moved, err)
	}
}

// rolledBack leaves the store as a rollback does: a run of the newer release, one of this release behind it, and
// the control in force.
func rolledBack(t *testing.T, g *wakeGuard, control string) {
	t.Helper()
	s := g.serving()
	first, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	asksIn(t, first, unreadableRun, `{"addedByANewerRelease":true,`+leadAsks[1:])
	asksIn(t, first, answeredRun, leadAsks)
	if control == store.ControlNone {
		return
	}
	state := store.ControlState{Action: control, Revision: 1, Who: leadRole, At: time.Now()}
	record := store.ControlRecord{Action: control, Outcome: store.ControlApplied, Who: leadRole, At: time.Now()}
	if _, err := first.SetControl(state, record); err != nil {
		t.Fatal(err)
	}
}

// startedOver starts the guard as serve and wake do, and gives what the second run came to.
func startedOver(t *testing.T, g *wakeGuard) string {
	t.Helper()
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	if err := startSlowTools(s, e, api); err != nil {
		t.Fatalf("AC-105 one run that cannot be read stopped the start: %v", err)
	}
	e.Wait()
	run, _, err := opened.LoadRun(answeredRun)
	if err != nil {
		t.Fatal(err)
	}
	return run.Status
}

// A waiting run whose plan a newer release wrote cannot be read after a rollback. Every start goes on without it, says
// which run it is, and still reaches the run behind it, also while an emergency stop holds the waiting runs.
//
// @obligation AC-105
func TestAC105ARunThatCannotBeReadStopsNoStartAndIsNamedInTheLog(t *testing.T) {
	for control, want := range map[string]string{
		store.ControlNone: store.RunStopped, store.ControlEmergencyStop: store.RunHeld,
	} {
		t.Run("control "+control, func(t *testing.T) {
			g := newWakeGuard(t, map[string]string{lookerAgent: leadAsks}, routesOf(lookRoute))
			rolledBack(t, g, control)
			for range 3 {
				if got := startedOver(t, g); got != want {
					t.Fatalf("AC-105 the run behind it is %s, want %s", got, want)
				}
			}
			if logged := g.logs.String(); !strings.Contains(logged, `"runId":"`+unreadableRun+`"`) {
				t.Errorf("AC-105 the log does not name the run: %s", logged)
			}
		})
	}
}
