package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/keyedwire"
	"github.com/baori-ai/baori/runtime/internal/controls/gateevent"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// caps is AWS as the guard on Lambda sees it: it keeps each cap put on the running copies of a function,
// and refuses the ones it is told to.
func caps(t *testing.T, g *wakeGuard, refuses func(body string) bool) *[]string {
	t.Helper()
	asked := &[]string{}
	aws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if refuses(string(body)) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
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

// raisedOverARun gives a guard whose stop was raised over one running run that has come to rest since, and the caps AWS
// was asked for.
func raisedOverARun(t *testing.T, refuses func(body string) bool) (*wakeGuard, *[]string) {
	t.Helper()
	g := newWakeGuard(t, map[string]string{nudgedAgent: nudgedPlan}, routesOf(nudgedRoute))
	runID := g.startRun(nudgedAgent)
	asked := caps(t, g, refuses)
	g.moved(runID, store.RunRunning)
	event, earlier := gateevent.New(gateevent.RaiseStop, gateevent.SignerEgret, "egret", slotAt(9)), 40
	event.Earlier = &earlier
	if err := controlEvent(t.Context(), g.serving(), event, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	g.moved(runID, store.RunWaiting)
	return g, asked
}

func (g *wakeGuard) sweeps() {
	g.t.Helper()
	sweep := wakes.Wake{Kind: wakes.KindSweep, Name: wakes.DailyName}
	if outcome, err := g.wake(sweep, slotAt(9).Add(time.Minute)); err != nil {
		g.t.Fatalf("the wake gave %s and %v", outcome, err)
	}
}

const (
	capPath     = "PUT /2017-10-31/functions/baori-acme/concurrency "
	capOfOneRun = `{"ReservedConcurrentExecutions":18}`
	capOfNone   = `{"ReservedConcurrentExecutions":10}`
)

// AC-88: the cap of an emergency stop follows the runs down: raised over one running run, it falls
// to what the console needs at the first wake of the guard after that run came to rest.
//
// @obligation AC-88
func TestAC88AWakeUnderAStopLowersTheCapOnceNoRunRuns(t *testing.T) {
	g, asked := raisedOverARun(t, func(string) bool { return false })
	g.sweeps()
	if want := []string{capPath + capOfOneRun, capPath + capOfNone}; !slices.Equal(*asked, want) {
		t.Fatalf("AC-88 the caps were %q, want %q", *asked, want)
	}
}

// A cap AWS refuses to lower is logged and fails no wake, as the flag holds the stop.
//
// @obligation AC-88
func TestAC88ACapAWakeCannotLowerIsLoggedAndTheWakeGoesOn(t *testing.T) {
	g, asked := raisedOverARun(t, func(body string) bool { return body == capOfNone })
	g.sweeps()
	if len(*asked) != 1 || !strings.Contains(g.logs.String(), "the capacity of the emergency stop was not lowered") {
		t.Fatalf("AC-88 the caps were %q and the log is %s", *asked, g.logs.String())
	}
}
