package callback_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/callback"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/storetest"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// AC-59: a signed delivery of a response no parked step saved, whose metadata names a parked step, is refused and
// logged, and the step keeps waiting on the response it saved.
func TestAC59AResponseNoParkedStepSavedIsRefusedAndLoggedAndNothingIsApplied(t *testing.T) {
	t.Run("AC-59: a response no parked step saved is refused and logged and nothing is applied", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			kept, f := storetest.Open(t), newFixture()
			g := newGuard(t, kept, f, frontdesk.NewInside(time.Now), engine.Options{})
			var logged bytes.Buffer
			g.hook.Logger = slog.New(slog.NewTextHandler(&logged, nil))
			runID := g.start(planOf(t, callbackHead, quietStep+`}`))
			f.mu.Lock()
			f.metadata["resp_forged"] = f.metadata[responseOne]
			f.mu.Unlock()
			f.finish("resp_forged", "parcel")
			expect(t, "the forged response", g.deliver("evt_1", "resp_forged", time.Now(), hookSecret),
				http.StatusForbidden)
			run, res := loaded(t, kept, runID)
			expect(t, "the run", run.Status, store.RunWaiting)
			expect(t, "the step", res.Status, events.StatusWaiting)
			expect(t, "the saved response", responseOf(res), responseOne)
			if !strings.Contains(logged.String(), "resp_forged") {
				t.Errorf("the refusal was not logged: %s", logged.String())
			}
		})
	})
}

// AC-59: a response saved by a parked step under another connection is refused, and its attempt is the saved one.
func TestAC59AResponseSavedUnderAnotherConnectionIsRefused(t *testing.T) {
	t.Run("AC-59: a response saved under another connection is refused", func(t *testing.T) {
		parked := store.StepResult{Path: stepPath, Status: events.StatusWaiting, Attempt: 2, Output: map[string]any{
			callback.KeyResponse: responseOne, "connection": connection, "step": stepPath,
		}}
		provider := callback.Provider{Steps: stepsOf(func(string, string) (store.StepResult, error) { return parked, nil })}
		found := callback.Found{Ref: tickets.Ref{RunID: firstRun, Path: stepPath, Attempt: 7}, Finished: true}
		if _, err := provider.Parked(found, "azure", responseOne); !errors.Is(err, callback.ErrNotSaved) {
			t.Errorf("another connection: got %v, want ErrNotSaved", err)
		}
		if _, err := provider.Parked(found, connection, "resp_2"); !errors.Is(err, callback.ErrNotSaved) {
			t.Errorf("another response: got %v, want ErrNotSaved", err)
		}
		ref, err := provider.Parked(found, connection, responseOne)
		expect(t, "the saved response", err, nil)
		expect(t, "the attempt", ref.Attempt, 2)
		missing := callback.Provider{Steps: stepsOf(func(string, string) (store.StepResult, error) {
			return store.StepResult{}, store.ErrNotFound
		})}
		if _, err := missing.Parked(found, connection, responseOne); !errors.Is(err, callback.ErrNotSaved) {
			t.Errorf("no such step: got %v, want ErrNotSaved", err)
		}
		if _, err := (callback.Provider{}).Parked(found, connection, responseOne); !errors.Is(err, callback.ErrNotSaved) {
			t.Errorf("no step reads: got %v, want ErrNotSaved", err)
		}
	})
}

// stepsOf reads steps through a function.
type stepsOf func(runID, path string) (store.StepResult, error)

func (f stepsOf) Step(runID, path string) (store.StepResult, error) { return f(runID, path) }
