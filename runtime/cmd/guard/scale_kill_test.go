package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC17TheScaleChecksFailARunThatDidNotEndOrTookTooLong(t *testing.T) {
	loops := []scaleLoop{{path: madeLoop}}
	failed := scaleLife{run: store.Run{Status: store.RunFailed}}
	done := scaleLife{run: store.Run{Status: store.RunCompleted}}
	slow := scaleLife{run: store.Run{Status: store.RunCompleted}, took: scaleTimeLimit + 1}
	if c := lanesCheck(nil, failed, done); c.Status != scaleFail {
		t.Errorf("a failed in-order run: %+v", c)
	}
	if c := lanesCheck(nil, done, slow); c.Status != scaleFail || !strings.Contains(c.Reason, "more than") {
		t.Errorf("a slow run: %+v", c)
	}
	killedThenFailed := failed
	killedThenFailed.killed = true
	if c := restartCheck(loops, done, killedThenFailed); c.Status != scaleFail {
		t.Errorf("a run that failed after the restart: %+v", c)
	}
	if c := reduceCheck(loops, nil); c.Status != scaleSkipped {
		t.Errorf("no reduce: %+v", c)
	}
}

func TestAC18AGuardThatCannotStartFailsAcceptance4WithItsSentence(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/orders.json", scalePlanText)
	writeFile(t, ".baori/store.json", "{")
	var out bytes.Buffer
	err := runScale(context.Background(), []string{"--agent=orders"}, &out,
		slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	var report scaleReport
	_ = json.Unmarshal(out.Bytes(), &report)
	if err != nil || len(report.Checks) != 1 || report.Checks[0].Status != scaleFail ||
		!strings.Contains(report.Checks[0].Reason, "starting the guard") {
		t.Errorf("a guard that cannot start gave %+v (%v)", report, err)
	}
}

// scaleItems is how many items acceptance 4 runs (the scale mode fails it when the shuffled run takes more than
// NFR-4's 300 seconds): 200 in CI (NFR-4's guard), BAORI_SCALE_ITEMS for the full 10,000.
func scaleItems(t *testing.T) int {
	t.Helper()
	n := 200
	if given := os.Getenv("BAORI_SCALE_ITEMS"); given != "" {
		if _, err := fmt.Sscan(given, &n); err != nil || n < 1 {
			t.Fatalf("BAORI_SCALE_ITEMS is %q", given)
		}
	}
	return n
}

func TestAC17Acceptance4AnEachWithTinyPagesInShuffledLanesMatchesTheInOrderRunWithinTheTimeLimit(t *testing.T) {
	n := scaleItems(t)
	began := time.Now()
	report := scaleOf(t, scalePlanText, scaleAgent, scaleWorker(n, false), `{"input":{}}`)
	took := time.Since(began)
	if check := statusOf(report, "4"); check.Status != scalePass {
		t.Fatalf("acceptance 4 at %d items: %+v", n, check)
	}
	killed := checkKilledMidBatch(t, report, n)
	t.Logf("acceptance 6 and 7 at %d items, killed mid-batch %t", n, killed)
	t.Logf("acceptance 4 at %d items: %s; the three runs of the scale mode took %s", n,
		statusOf(report, "4").Reason, took.Round(time.Millisecond))
}

// checkKilledMidBatch holds acceptance 6 and 7 to the honest outcome of a run of n items, whichever it was. Past one
// checkpoint batch the guard is always killed mid-batch. Within one, under test-fast a loop also checkpoints on the
// wall clock, so a busy machine may still kill it mid-batch: then both must pass with their proof, and otherwise both
// must be skipped saying the guard was never killed. It says whether the guard was killed.
func checkKilledMidBatch(t *testing.T, report scaleReport, n int) bool {
	t.Helper()
	actions, restart := statusOf(report, "6"), statusOf(report, "7")
	killed := restart.Status != scaleSkipped
	if !killed {
		if n > loop.BatchCap {
			t.Errorf("acceptance 7 at %d items, past one checkpoint batch, was not killed mid-batch: %+v", n, restart)
		}
		for _, check := range []scaleCheck{actions, restart} {
			if check.Status != scaleSkipped || !strings.Contains(check.Reason, "never killed mid-batch") {
				t.Errorf("acceptance %s at %d items with no kill mid-batch: %+v", check.Acceptance, n, check)
			}
		}
		return false
	}
	if actions.Status != scalePass || !strings.Contains(actions.Reason, "killed mid-batch after") {
		t.Errorf("acceptance 6 at %d items, killed mid-batch: %+v", n, actions)
	}
	if restart.Status != scalePass || !strings.Contains(restart.Reason, "killed mid-batch, the run continued") {
		t.Errorf("acceptance 7 at %d items, killed mid-batch: %+v", n, restart)
	}
	return true
}

func TestAC17AcceptanceSixAndSevenAreHeldToTheHonestOutcomeWhetherOrNotTheTimerKilledTheGuardEarly(t *testing.T) {
	loops := []scaleLoop{{path: madeLoop}}
	done := scaleLife{run: store.Run{Status: store.RunCompleted}}
	killed := done
	killed.killed, killed.sentBefore = true, 3
	for _, restarted := range []scaleLife{done, killed} {
		report := scaleReport{Checks: judge(loops, done, done, restarted)}
		if got := checkKilledMidBatch(t, report, loop.BatchCap-300); got != restarted.killed {
			t.Errorf("killed mid-batch read as %t, want %t: %+v", got, restarted.killed, report.Checks)
		}
	}
}
