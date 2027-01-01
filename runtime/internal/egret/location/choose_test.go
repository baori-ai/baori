package location

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/pinwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// waitingRig is a gate whose driver reaches the real guard's store and engine.
type waitingRig struct {
	*opsRig
	store *embedded.Store
	stub  *workertest.Stub
}

func newWaitingRig(t *testing.T) *waitingRig {
	t.Helper()
	opened, err := embedded.Open(t.Context(), filepath.Join(t.TempDir(), "run", "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	r := &waitingRig{opsRig: newOpsRig(t), store: opened, stub: workertest.New()}
	guard := engine.New(engine.Options{
		Store: opened, Worker: r.stub, Hub: events.NewHub(), Logger: slog.New(slog.DiscardHandler),
	})
	t.Cleanup(guard.Close)
	r.cloud.choose = func(ctx context.Context, choice drivers.PinChoice, asked drivers.Asked) (drivers.PinsChosen, error) {
		event := gateevent.New(gateevent.ChoosePins, asked.Kind, asked.Person, asked.At)
		if event.Release, event.Choice = choice.Release, gateevent.Keep; choice.Cancel {
			event.Choice = gateevent.Cancel
		}
		answer, err := pinwire.Choose(ctx, r.store, guard, event)
		return drivers.PinsChosen{
			Already: answer.Already, Ended: answer.Ended, Stays: answer.Stays, More: answer.More,
		}, err
	}
	return r
}

func (r *waitingRig) parked(t *testing.T, id, digest, status string) {
	t.Helper()
	err := r.store.CreateRun(store.Run{
		ID: id, Status: status, Created: now, Origin: store.Origin{ReleaseDigest: digest},
		Plan: json.RawMessage(`{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (r *waitingRig) is(t *testing.T, id, status string) store.Run {
	t.Helper()
	run, _, err := r.store.LoadRun(id)
	if err != nil || run.Status != status {
		t.Fatalf("AC-104 %s is %s (%v), want %s", id, run.Status, err, status)
	}
	return run
}

func choosing(digest, choice string) func(map[string]any) {
	return with("values", map[string]any{"release_digest": digest, "choice": choice})
}

// @obligation AC-104
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC104APersonCancelsTheWaitingRunsOfOneReleaseAndAnUnknownWriteStays(t *testing.T) {
	r := newWaitingRig(t)
	r.parked(t, "run_1", release(1), store.RunParked)
	r.parked(t, "run_2", release(1), store.RunWaiting)
	r.parked(t, "run_3", release(1), store.RunParked)
	r.parked(t, "run_4", release(2), store.RunParked)
	r.parked(t, "run_5", release(1), store.RunRunning)
	if err := r.store.CreateOperation(store.Operation{
		ID: "op_1", RunID: "run_3", Path: "send", Tool: "mail/send", Status: store.OpUnknown, Created: now,
	}); err != nil {
		t.Fatal(err)
	}
	cancel := choosing(release(1), gateevent.Cancel)
	r.send(t, egretKey, r.ask(OpPinnedChoose, cancel)).is(t, http.StatusForbidden, chain.CodeGateCallerNotAllowed)
	r.is(t, "run_1", store.RunParked)
	result := r.send(t, person, r.ask(OpPinnedChoose, cancel)).good(t).Result
	if *result.RunsEnded != 2 || result.Note == nil || !strings.Contains(*result.Note, "run_3") ||
		strings.Contains(*result.Note, "run_1") {
		t.Fatalf("AC-104 the cancel answered %+v", result)
	}
	for _, id := range []string{"run_1", "run_2"} {
		if run := r.is(t, id, store.RunStopped); !strings.Contains(run.Reason, r.w.keys[person].entry.Person) {
			t.Errorf("AC-104 %s ended with %q, which names no person", id, run.Reason)
		}
	}
	r.is(t, "run_3", store.RunParked)
	r.is(t, "run_4", store.RunParked)
	r.is(t, "run_5", store.RunRunning)
	if calls := len(r.stub.Calls()); calls != 0 {
		t.Errorf("AC-104 the cancel called the worker %d times", calls)
	}
	if again := r.send(t, person, r.ask(OpPinnedChoose, cancel)).good(t); *again.Result.RunsEnded != 0 {
		t.Errorf("AC-104 a second cancel ended %d runs", *again.Result.RunsEnded)
	}
	keep := choosing(release(2), gateevent.Keep)
	r.send(t, person, r.ask(OpPinnedChoose, keep)).good(t)
	if again := r.send(t, person, r.ask(OpPinnedChoose, keep)).good(t); again.Outcome != outcomeAlready {
		t.Errorf("a release kept twice answered %s", again.Outcome)
	}
}

// A choice that cannot go on says why, and a cancel that did not reach every run is asked again with the same key.
func TestAFullKeepNamesItsCountsAndACancelCutShortIsFinishedByTheSameWish(t *testing.T) {
	r := newOpsRig(t)
	r.cloud.choose = func(context.Context, drivers.PinChoice, drivers.Asked) (drivers.PinsChosen, error) {
		return drivers.PinsChosen{}, &drivers.PinLimitError{
			Releases: 11, Allowed: 10, Runs: 14, Oldest: oldestWait,
		}
	}
	got := r.send(t, person, r.ask(OpPinnedChoose))
	got.is(t, http.StatusConflict, chain.CodeGatePinLimit)
	if text := string(got.raw); !strings.Contains(text, `"waiting_runs":14`) || !strings.Contains(text, "11 older") {
		t.Errorf("the refusal is %s", text)
	}
	left := 2
	r.cloud.choose = func(context.Context, drivers.PinChoice, drivers.Asked) (drivers.PinsChosen, error) {
		left--
		return drivers.PinsChosen{Ended: 500, More: left > 0}, nil
	}
	same := with("idempotency_key", "wish-to-cancel-them-all")
	cancel := choosing(release(1), gateevent.Cancel)
	if first := r.send(t, person, r.ask(OpPinnedChoose, cancel, same)).good(t); first.Result.Note == nil {
		t.Error("a cancel that left runs does not say so")
	}
	r.send(t, person, r.ask(OpPinnedChoose, cancel, same)).good(t)
	if left != 0 {
		t.Errorf("the same wish did not go on: %d", left)
	}
}

// @obligation AC-103
func TestAC103TheGateRefusesADeployOverTheLimitWithItsCountsAndPutsNothingBack(t *testing.T) {
	r := newDeployRig(t, nil)
	r.deploy.refuses = &drivers.PinLimitError{Releases: 6, Allowed: 5, Runs: 14, Oldest: oldestWait}
	got := r.send(t, stagingPath, r.upload(t, 1, 1))
	got.is(t, http.StatusConflict, chain.CodeGatePinLimit)
	if text := string(got.raw); !strings.Contains(text, "6 older releases") || !strings.Contains(text, "14 runs") {
		t.Errorf("AC-103 the refusal is %s", text)
	}
	if made := r.deploy.deployed(); len(made) != 1 {
		t.Errorf("AC-103 the gate deployed %v, want the one refused deploy and nothing put back", made)
	}
}
