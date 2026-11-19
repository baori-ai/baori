package modelmode_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/modelmode"
)

func pick(t *testing.T, ask modelmode.Ask, mode, reason string) {
	t.Helper()
	if got := modelmode.Pick(ask); got.Mode != mode || got.Reason != reason {
		t.Errorf("%+v picked %+v, want %s (%s)", ask, got, mode, reason)
	}
}

func TestAC53TheSwitchPicksLiveForAStreamedStepAndCallbackForAQuietStepOnABackgroundDriver(t *testing.T) {
	pick(t, modelmode.Ask{Public: true, Background: true}, modelmode.Live, modelmode.ReasonPublic)
	pick(t, modelmode.Ask{Background: true}, modelmode.Callback, "")
	pick(t, modelmode.Ask{Override: modelmode.Callback, Background: true}, modelmode.Callback, "")
}

func TestAC50AStepOnADriverWithNoCallbacksRunsLiveAndAPublicCallbackFallsBackToLive(t *testing.T) {
	pick(t, modelmode.Ask{}, modelmode.Live, modelmode.ReasonDriver)
	pick(t, modelmode.Ask{Override: modelmode.Callback}, modelmode.Live, modelmode.ReasonDriver)
	pick(t, modelmode.Ask{Override: modelmode.Callback, Public: true, Background: true}, modelmode.Live,
		modelmode.ReasonPublic)
}

func TestAC51ACallbackCapableStepWithACallerWaitingRunsLiveAndSaysWhy(t *testing.T) {
	pick(t, modelmode.Ask{Waiting: true, Background: true}, modelmode.Live, modelmode.ReasonCaller)
	pick(t, modelmode.Ask{Override: modelmode.Callback, Waiting: true, Background: true}, modelmode.Live,
		modelmode.ReasonCaller)
}

func TestAC52TheSwitchNeverPicksBatch(t *testing.T) {
	for _, override := range []string{"", modelmode.Live, modelmode.Callback, modelmode.Batch} {
		for _, background := range []bool{false, true} {
			ask := modelmode.Ask{Override: override, Background: background}
			if got := modelmode.Pick(ask); got.Mode == modelmode.Batch {
				t.Errorf("%+v picked batch", ask)
			}
		}
	}
	pick(t, modelmode.Ask{Override: modelmode.Batch, Background: true}, modelmode.Live, modelmode.ReasonBatch)
	pick(t, modelmode.Ask{Override: modelmode.Live, Background: true}, modelmode.Live, "")
}

func TestTheCallersHoldOnlyARunACallerWaitsForUntilItsFirstDriveEnds(t *testing.T) {
	var callers modelmode.Callers
	callers.Hold("quiet", false)
	callers.Hold("waited", true)
	if callers.Waits("quiet") || !callers.Waits("waited") {
		t.Fatalf("quiet waits %v, waited waits %v", callers.Waits("quiet"), callers.Waits("waited"))
	}
	callers.Drop("waited")
	if callers.Waits("waited") {
		t.Fatal("a dropped run is still waited for")
	}
}
