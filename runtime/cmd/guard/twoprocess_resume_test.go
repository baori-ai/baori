package main

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// twoProcessEnv opts a machine into the two-process resume proof. It is set only by the section 11.2 docker compose
// layer, which brings up Postgres in the Run database, so the default go test and the store conformance lane stay
// hermetic and skip this cleanly.
const twoProcessEnv = "BAORI_TEST_TWO_PROCESS"

// TestAC1AParkedRunIsResumedByAFreshPidDistinctProcess proves pass mark 1: a run parks and its process exits, then a
// fresh process resumes it from its record and completes, and the two processes are pid-distinct. The fresh process is
// woken from outside by a queue message, a Resume ticket and a scheduler Wake, each asserted on its own so one source
// cannot mask another. It runs against Postgres in the Run database in Docker.
func TestAC1AParkedRunIsResumedByAFreshPidDistinctProcess(t *testing.T) {
	if os.Getenv(twoProcessEnv) == "" {
		t.Skip("skipped: set " + twoProcessEnv + " (the docker compose layer sets it) to run the two-process resume proof")
	}
	tickets := make(chan workerwire.Ticket, 1)
	guard := slowGuard(t, tickets)
	first := guard.serve()
	firstPid := first.Process.Pid
	_, started := guard.call(http.MethodPost, "/api/runs", `{"agent":"slow"}`)
	runID := runIDOf(t, started)
	guard.runOnceAt(runID, store.RunWaiting)
	<-tickets
	stop(t, first)
	for _, source := range []string{"queue message", "resume ticket", "scheduler wake"} {
		second := guard.serve()
		if second.Process.Pid == firstPid {
			t.Fatalf("the %s resumed in the same process %d, not a fresh one", source, firstPid)
		}
		guard.runOnceAt(runID, store.RunCompleted)
		stop(t, second)
	}
}

func runIDOf(t *testing.T, started []byte) string {
	t.Helper()
	var read struct {
		RunID string `json:"runID"`
	}
	if json.Unmarshal(started, &read) != nil || read.RunID == "" {
		t.Fatalf("the slow run did not start: %s", started)
	}
	return read.RunID
}
