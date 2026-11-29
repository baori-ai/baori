package gcp_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/jobrun"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// stopSignals is how many stop signals a test sends before the drive reads one, as a cloud may send SIGTERM twice,
// so every send finds room and no sender is left blocked when the test ends.
const stopSignals = 2

// @obligation SV-83
// @obligation AC-49
func TestAC49AStopSignalMidStepOnTheRunJobSavesTheRunAndArmsOneContinueWakeThroughTheSharedJobrunPackage(t *testing.T) {
	h, ref := ready(t)
	run := h.fake.jobOf(ref, jobrun.KindRun)
	timeout := run["template"].(doc)["template"].(doc)["timeout"].(string)
	span, err := time.ParseDuration(strings.TrimSuffix(timeout, "s") + "s")
	if err != nil {
		t.Fatalf("the run job timeout %q: %v", timeout, err)
	}
	stop := make(chan os.Signal, stopSignals)
	started := h.clock.Now()
	execution := jobrun.Execution{Started: started, Timeout: span, Stop: stop}
	saved, running := []string{}, make(chan struct{})
	onStop := jobrun.Continue(func(_ context.Context, id string) error { saved = append(saved, id); return nil },
		h.held, h.clock.Now)
	go func() { <-running; stop <- os.Interrupt; stop <- os.Interrupt }()
	err = execution.Drive(t.Context(), "run-1", func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		return ctx.Err()
	}, onStop)
	armed := len(h.held.once) == 1 && h.held.once[0].Name == wakes.ForContinue("run-1", started).Name
	if err != nil || len(saved) != 1 || !armed {
		t.Fatalf("got %v, saved %v and %d wakes armed, want the run saved and one continue wake", err, saved,
			len(h.held.once))
	}
	if !execution.End().Equal(started.Add(time.Hour)) {
		t.Errorf("the invocation end is %v, want the start plus the run job's hour", execution.End())
	}
}

func TestAC49TheDueJobIsTheSharedDueJobSoItsCommandLineAndCadenceAreTheSameAsAzures(t *testing.T) {
	h, ref := ready(t)
	want := jobrun.DueJob(ref.ID+"-due", baseImage, 5*time.Minute)
	got := jobContainer(h.fake.jobOf(ref, jobrun.KindDue))
	if strings.Join(toStrings(got["args"]), " ") != strings.Join(jobrun.ArgsOf(want), " ") ||
		strings.Join(toStrings(got["command"]), " ") != jobrun.Bootstrap ||
		h.fake.tickOf(ref)["schedule"] != want.Cadence {
		t.Errorf("the due job runs %v on %v, want %v on %v", got["args"], h.fake.tickOf(ref)["schedule"], want.Args,
			want.Cadence)
	}
}
