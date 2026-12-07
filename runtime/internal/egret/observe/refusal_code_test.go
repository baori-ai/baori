package observe

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation AC-24
// TestAC24ARoadRefusalBeforeTheRunnerReachesTheNextObservedState proves a refusal a road handler writes before the
// runner, plugged in through road.WithOnRefuse, shows as the last refusal with its code and is counted by its class.
func TestAC24ARoadRefusalBeforeTheRunnerReachesTheNextObservedState(t *testing.T) {
	var log bytes.Buffer
	observer := &Observer{Guard: fixedGuard{}, Refusals: NewRefusals(clock{now: time.Unix(500, 0)}, &log, sequence())}
	refuse := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":"` + chain.CodeDesiredOldSequence + `"}`))
	})
	handler := road.WithOnRefuse(refuse, observer.RoadRefused)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/x", http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), request)
	state := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	if state.LastRefusal == nil || state.LastRefusal.Code != chain.CodeDesiredOldSequence ||
		state.LastRefusal.CorrelationID != "corr1" {
		t.Fatalf("the road refusal did not reach observed state: %+v", state.LastRefusal)
	}
	if state.Refusals == (egret.Refusals{}) {
		t.Fatalf("the road refusal was not counted: %+v", state.Refusals)
	}
	if err := state.Valid(); err != nil {
		t.Fatalf("the observed state is not valid: %v", err)
	}
	var none *Observer
	none.RoadRefused("x", "")
	(&Observer{}).RoadRefused("x", "")
}

// @obligation AC-24
// TestAC24AFailedReleaseCarriesItsCodeInObservedState proves a failed release reaches observed state with the code
// the runner gave, or a fixed one when it gave none, and that a release in any other stage carries no code.
func TestAC24AFailedReleaseCarriesItsCodeInObservedState(t *testing.T) {
	progress := &road.Progress{}
	digest := "sha256:" + string(bytes.Repeat([]byte("a"), 64))
	progress.Record("staging", digest, seams.Outcome{Stage: seams.StageFailed, Code: "check-failed"})
	progress.Record("demo", digest, seams.Outcome{Stage: seams.StageFailed})
	progress.Record("qa", digest, seams.Outcome{Stage: seams.StageLive})
	observer := &Observer{
		Guard: fixedGuard{}, Refusals: NewRefusals(clock{}, &bytes.Buffer{}, nil),
		Road: Road{Stages: func(context.Context) []egret.ObservedProgress { return progress.Blocks() }},
	}
	state := observer.Observe(context.Background(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
	got := map[string]string{}
	for _, row := range state.Progress {
		got[row.Environment] = row.Code
	}
	want := map[string]string{"staging": "check-failed", "demo": road.ReleaseFailedCode, "qa": ""}
	if len(got) != 3 || got["staging"] != want["staging"] || got["demo"] != want["demo"] || got["qa"] != "" {
		t.Fatalf("got %v, want %v", got, want)
	}
	if err := state.Valid(); err != nil {
		t.Fatalf("a failed release with its code is refused: %v", err)
	}
	state.Progress[0].Code = ""
	if state.Progress[0].Stage == egret.StageFailed && state.Valid() == nil {
		t.Fatalf("a failed release with no code was taken")
	}
}
