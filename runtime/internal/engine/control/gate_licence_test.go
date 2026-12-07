package control_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

const customerAgent = "refund"

// stops is a RunStops that stops the agents it names and counts each question.
type stops struct {
	agents map[string]bool
	asked  int
}

func (s *stops) StopsRun(agent string) (string, bool) {
	s.asked++
	if s.agents[agent] {
		return "The licence ended.", true
	}
	return "", false
}

// licenceGate is a gate over no controls whose checkpoint asks Momo's licence in dir, on the clock at.
func licenceGate(t *testing.T, kit licencetest.Kit, dir string, at func() time.Time) control.Gate {
	t.Helper()
	runs := licence.NewRuns(kit.Keys(t), licence.Folder{Dir: dir}, licence.ModeGuard, licence.NewClock(at, dir))
	return control.New(control.WithRunStops(nil, runs))
}

// @obligation AC-41
// TestAC41TheCheckpointStopsAStoreAgentRunWhoseLicenceCloses lets a Momo run go on while its licence is open, then
// stops it at the next checkpoint once the licence is closed: stop, not hold, so the run ends with the reason and no
// control starts it again by itself, even when a newer open licence arrives.
func TestAC41TheCheckpointStopsAStoreAgentRunWhoseLicenceCloses(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountOpen))
	gate := licenceGate(t, kit, dir, func() time.Time { return noon().Add(time.Hour) })
	if verdict, stop := gate.CheckpointOf(licence.Momo); stop || verdict.Outcome != seams.OutcomeAsToday {
		t.Fatalf("an open licence stopped the run: %+v", verdict)
	}
	kit.Hold(t, dir, kit.Licence(noon().Add(time.Minute), licence.AccountClosed))
	verdict, stop := gate.CheckpointOf(licence.Momo)
	if want := (seams.Verdict{
		Outcome: seams.OutcomeStop, Action: control.LicenceAction, Name: control.LicenceName, Who: control.LicenceWho,
		Reason: verdict.Reason, Sentence: verdict.Reason,
	}); !stop || verdict != want || verdict.Reason == "" {
		t.Fatalf("a closed licence gave %+v, %v", verdict, stop)
	}
	endsStopped(t, verdict)
	kit.Hold(t, dir, kit.Licence(noon().Add(2*time.Minute), licence.AccountOpen))
	if _, again := gate.CheckpointOf(licence.Momo); again {
		t.Error("a newer open licence still stops new work")
	}
	if step := control.Step(store.RunStopped, seams.Verdict{Outcome: seams.OutcomeAsToday}); step != "" {
		t.Errorf("a run the licence stopped takes the step %q by itself", step)
	}
}

// endsStopped acts on the verdict at a running Momo run's checkpoint and fails unless the run is stopped, not held,
// with one control.applied of action stop and the reason on its record.
func endsStopped(t *testing.T, verdict seams.Verdict) {
	t.Helper()
	var armed []wakes.Wake
	run := &moving{record: store.Run{ID: heldRun, Agent: licence.Momo, Status: store.RunRunning}}
	if acting(memory.New(), &armed).Checkpoint(run, verdict) || len(run.applied) != 1 ||
		run.applied[0]["action"] != control.LicenceAction || run.record.Reason != control.Reason(verdict) {
		t.Fatalf("the checkpoint held the run or recorded %+v", run.applied)
	}
}

// @obligation AC-41
// TestAC41AControlInForceIsAskedFirst stops a run as the control in force says before the licence is asked, and a
// gate with no RunStops, or no agent, answers as Checkpoint does.
func TestAC41AControlInForceIsAskedFirst(t *testing.T) {
	asked := &stops{agents: map[string]bool{licence.Momo: true}}
	stopped := control.New(control.WithRunStops(all(seams.OutcomeStop), asked))
	if verdict, stop := stopped.CheckpointOf(licence.Momo); !stop || verdict.Name != stopName || asked.asked != 0 {
		t.Errorf("under Stop the checkpoint gave %+v after %d questions", verdict, asked.asked)
	}
	if _, stop := control.New(nil).CheckpointOf(licence.Momo); stop {
		t.Error("a gate with no RunStops stopped a run")
	}
	gate := control.New(control.WithRunStops(all(seams.OutcomeAsToday), asked))
	if _, stop := gate.CheckpointOf(""); stop || asked.asked != 0 {
		t.Error("a run with no agent was asked about")
	}
	if verdict, stop := gate.CheckpointOf(licence.Momo); !stop || verdict.Sentence != "The licence ended." {
		t.Errorf("RunStops did not stop Momo: %+v", verdict)
	}
	plain := all(seams.OutcomeQueue)
	if got := control.WithRunStops(plain, nil); got == nil {
		t.Error("a nil RunStops lost the controls")
	}
}

// @obligation AC-42
// TestAC42ACustomersOwnAgentIsNeverStoppedByALicence goes on at every checkpoint of a customer's own agent, even
// with Momo's licence closed, and the other columns answer as the controls do.
func TestAC42ACustomersOwnAgentIsNeverStoppedByALicence(t *testing.T) {
	kit, dir := licencetest.New(t, licence.Momo), t.TempDir()
	kit.Hold(t, dir, kit.Licence(noon(), licence.AccountClosed))
	gate := licenceGate(t, kit, dir, func() time.Time { return noon().Add(time.Hour) })
	if verdict, stop := gate.CheckpointOf(customerAgent); stop {
		t.Errorf("the customer's own agent was stopped: %+v", verdict)
	}
	if _, stop := gate.CheckpointOf(licence.Momo); !stop {
		t.Error("Momo on a closed licence went on")
	}
	if err := gate.AtOnce(); err != nil {
		t.Errorf("a licence refused a new run at once: %v", err)
	}
	if queued, err := gate.Start(); queued || err != nil {
		t.Errorf("a licence changed the start: %v, %v", queued, err)
	}
	paused := control.New(control.WithRunStops(all(seams.OutcomeQueue), &stops{}))
	if queued, err := paused.Start(); !queued || err != nil {
		t.Errorf("the controls under a RunStops did not queue: %v, %v", queued, err)
	}
}
