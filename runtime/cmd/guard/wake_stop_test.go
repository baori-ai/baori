package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// caps is AWS as the guard on Lambda sees it: it keeps each cap put on the running copies of a function.
func caps(t *testing.T, g *wakeGuard) *[]string {
	t.Helper()
	asked := &[]string{}
	aws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*asked = append(*asked, r.Method+" "+r.URL.Path+" "+string(body))
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(aws.Close)
	g.env = func(key string) string {
		return map[string]string{
			"BAORI_DRIVERS_AWS_ENDPOINT": aws.URL, keyRegion: sampleRegion, awsKeyID: "a",
			awsSecret: "b", keyedwire.FunctionNameKey: "baori-acme",
		}[key]
	}
	return asked
}

// moved puts a run of the kept store in a status, as the copy of the guard that drives it does.
func (g *wakeGuard) moved(runID, status string) {
	g.t.Helper()
	g.kept(func(held store.Store) {
		run, _, err := held.LoadRun(runID)
		if err == nil {
			run.Status = status
			err = held.UpdateRun(run)
		}
		if err != nil {
			g.t.Fatal(err)
		}
	})
}

// AC-88: the cap of an emergency stop follows the runs down: raised over one running run, it falls
// to what the console needs at the first wake of the guard after that run came to rest.
//
// @obligation AC-88
func TestAC88AWakeUnderAStopLowersTheCapOnceNoRunRuns(t *testing.T) {
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(nudgedRoute))
	runID := g.startRun(nudgedAgent)
	asked := caps(t, g)
	g.moved(runID, store.RunRunning)
	event, earlier := gateevent.New(gateevent.RaiseStop, gateevent.SignerEgret, "egret", slotAt(9)), 40
	event.Earlier = &earlier
	if err := controlEvent(t.Context(), g.serving(), event, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	g.moved(runID, store.RunWaiting)
	sweep := wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName}
	if outcome, err := g.wake(sweep, slotAt(9).Add(time.Minute)); err != nil {
		t.Fatalf("the wake gave %s and %v", outcome, err)
	}
	path := "PUT /2017-10-31/functions/baori-acme/concurrency "
	want := []string{path + `{"ReservedConcurrentExecutions":18}`, path + `{"ReservedConcurrentExecutions":10}`}
	if !slices.Equal(*asked, want) {
		t.Fatalf("AC-88 the caps were %q, want %q", *asked, want)
	}
}
