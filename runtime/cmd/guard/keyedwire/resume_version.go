package keyedwire

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/engine/control"
	"github.com/baori-ai/baori/runtime/internal/engine/runlock"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// handedTerm is how long a hand-over holds the run's lease for the version it went to, which lets it go once it
// starts. A version that never starts leaves the run to the next sweep after that.
const handedTerm = 2 * time.Minute

// handedPrefix starts the lease holder of a run handed to a version.
const handedPrefix = "handed-to-"

// lookAgain is the wait between tries while another process holds the run's lease.
const lookAgain = 200 * time.Millisecond

// noFunction is what Lambda answers for a function version that is not there.
const noFunction = "ResourceNotFoundException"

// Why a run stays parked: no version may go on with it.
const (
	waits         = ". The run waits and no other version goes on with it; a person can cancel it."
	missingWords  = "The version this run started on is no longer there"
	pulledWords   = "The release this run started on was pulled"
	schemaWords   = "This run started on store schema %d and the store now has schema %d"
	handedLogged  = "a run was handed to the version it started on"
	handingFailed = "a run could not be handed to the version it started on, the next sweep tries again"
)

// Resumed is the engine as a hand-over reaches it.
type Resumed interface {
	Effects() control.Parked
	ParkUnavailable(runID, sentence string) error
	Resume(runID string)
}

// Records is the run database as a hand-over reads and marks a run.
type Records interface {
	runlock.Leaser
	LoadRun(runID string) (store.Run, []store.StepResult, error)
	UpdateRun(run store.Run) error
}

// Versions hands each run that started on another version of the function to that version. Pulled says whether a
// person pulled a release; Next is asked first and takes the runs another part of the guard owns.
type Versions struct {
	Own    store.Origin
	Engine Resumed
	Runs   Records
	Invoke func(version string) wakes.Invoker
	Pulled func(ctx context.Context, digest string) (bool, error)
	Next   func(ctx context.Context, run store.Run) bool
	Clock  scheduler.Clock
	Logger *slog.Logger
}

// Owns says whether this guard leaves a run alone: another part owns it, or it started on another version. It then
// hands the run over once, unless a control is in force or no version may go on with it.
func (v Versions) Owns(ctx context.Context, run store.Run) bool {
	if v.Next != nil && v.Next(ctx, run) {
		return true
	}
	if !v.Elsewhere(run) {
		return false
	}
	if run.Status == store.RunParked && run.Reason == events.ParkVersionUnavailable {
		return true
	}
	if err := v.give(ctx, run); err != nil {
		v.Logger.Error(handingFailed, slog.String("runId", run.ID), slog.String("version", run.FunctionVersion),
			slog.Any("error", err))
	}
	return true
}

// Elsewhere says whether another version of the function started a run.
func (v Versions) Elsewhere(run store.Run) bool {
	own := v.Own.FunctionVersion
	return own != "" && run.FunctionVersion != "" && run.FunctionVersion != own
}

// give hands a run over, or does to it what the control in force does to a waiting run.
func (v Versions) give(ctx context.Context, run store.Run) error {
	effects := v.Engine.Effects()
	verdict, err := effects.Gate.Verdict(seams.ColumnParkedRuns)
	if err != nil {
		return err
	}
	if verdict.Outcome != seams.OutcomeAsToday {
		_, err = effects.Runs.Act(run.ID, verdict)
		return err
	}
	return v.hand(ctx, run)
}

// hand marks the run running under its lease and starts its version, which leaves a hand-over that failed to the next
// sweep. A run no version may go on with is parked.
func (v Versions) hand(ctx context.Context, run store.Run) error {
	id, holder := run.ID, handedPrefix+run.FunctionVersion
	if !v.claim(ctx, id, holder) {
		return nil
	}
	free := func() { _, _ = v.Runs.FreeLease(store.LeaseRun, id, holder) }
	run, _, err := v.Runs.LoadRun(id)
	if err != nil || stepplan.Final(run.Status) {
		free()
		return err
	}
	run.Status, run.Reason = store.RunRunning, ""
	if err = v.Runs.UpdateRun(run); err != nil {
		free()
		return err
	}
	sentence, err := v.start(ctx, run)
	switch {
	case err != nil:
		free()
	case sentence != "":
		free()
		return v.Engine.ParkUnavailable(run.ID, sentence+waits)
	default:
		v.Logger.Info(handedLogged, slog.String("runId", run.ID), slog.String("version", run.FunctionVersion))
	}
	return err
}

// claim takes the run's lease for the version it goes to. It waits while a guard drives or writes the run, and says
// no when the run was handed over already or the work ended.
func (v Versions) claim(ctx context.Context, runID, holder string) bool {
	for {
		now := v.Clock.Now()
		held, found, err := v.Runs.HeldLease(store.LeaseRun, runID, now)
		if err == nil && found && held.Holder == holder {
			return false
		}
		if err == nil && !found {
			lease := store.Lease{Scope: store.LeaseRun, Key: runID, Holder: holder, Until: now.Add(handedTerm)}
			if _, taken, err := v.Runs.TakeLease(lease, now); err == nil && taken {
				return true
			}
		}
		if v.Clock.Sleep(ctx, lookAgain) != nil {
			return false
		}
	}
}

// start invokes the version the run started on, or says why no version may go on with it.
func (v Versions) start(ctx context.Context, run store.Run) (string, error) {
	if run.SchemaVersion != v.Own.SchemaVersion {
		return fmt.Sprintf(schemaWords, run.SchemaVersion, v.Own.SchemaVersion), nil
	}
	if pulled, err := v.Pulled(ctx, run.ReleaseDigest); err != nil || pulled {
		return pulledWords, err
	}
	wake, err := wakes.ForResume(run.ID, run.FunctionVersion, v.Clock.Now())
	if err != nil {
		return "", err
	}
	if err = v.Invoke(run.FunctionVersion).Invoke(ctx, wake); call.Is(err, noFunction) {
		return missingWords, nil
	}
	return "", err
}

// Keyed is the handler of the resume wakes, none on a guard that keeps no runs.
func (v Versions) Keyed() map[string]KeyHandler {
	if v.Engine == nil {
		return nil
	}
	return map[string]KeyHandler{wakes.ResumePrefix: v.Resume}
}

// Resume is the keyed handler of a resume wake: the version a run was handed to lets the hand-over's lease go and goes
// on with the run from its record.
func (v Versions) Resume(_ context.Context, name string) error {
	keyed, ok := wakes.ResumeOf(name)
	if !ok {
		return errors.New("guard: the resume wake names no run")
	}
	if _, err := v.Runs.FreeLease(store.LeaseRun, keyed.Run, handedPrefix+v.Own.FunctionVersion); err != nil {
		return err
	}
	v.Engine.Resume(keyed.Run)
	return nil
}
