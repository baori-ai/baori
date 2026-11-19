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

	"github.com/baori-ai/baori/runtime/cmd/guard/scale"
	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC18AGuardThatCannotStartFailsAcceptance4WithItsSentence(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/orders.json", scalePlanText)
	writeFile(t, ".baori/store.json", "{")
	var out bytes.Buffer
	err := runScale(context.Background(), []string{"--agent=orders"}, &out,
		slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	var report scale.Report
	_ = json.Unmarshal(out.Bytes(), &report)
	if err != nil || len(report.Checks) != 1 || report.Checks[0].Status != scale.Fail ||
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
	if check := statusOf(report, "4"); check.Status != scale.Pass {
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
func checkKilledMidBatch(t *testing.T, report scale.Report, n int) bool {
	t.Helper()
	actions, restart := statusOf(report, "6"), statusOf(report, "7")
	killed := restart.Status != scale.Skipped
	if !killed {
		if n > loop.BatchCap {
			t.Errorf("acceptance 7 at %d items, past one checkpoint batch, was not killed mid-batch: %+v", n, restart)
		}
		for _, check := range []scale.Check{actions, restart} {
			if check.Status != scale.Skipped || !strings.Contains(check.Reason, "never killed mid-batch") {
				t.Errorf("acceptance %s at %d items with no kill mid-batch: %+v", check.Acceptance, n, check)
			}
		}
		return false
	}
	if actions.Status != scale.Pass || !strings.Contains(actions.Reason, "killed mid-batch after") {
		t.Errorf("acceptance 6 at %d items, killed mid-batch: %+v", n, actions)
	}
	if restart.Status != scale.Pass || !strings.Contains(restart.Reason, "killed mid-batch, the run continued") {
		t.Errorf("acceptance 7 at %d items, killed mid-batch: %+v", n, restart)
	}
	return true
}

func TestAC17AcceptanceSixAndSevenAreHeldToTheHonestOutcomeWhetherOrNotTheTimerKilledTheGuardEarly(t *testing.T) {
	loops := []scale.Loop{{Path: madeLoop}}
	done := scale.Life{Run: store.Run{Status: store.RunCompleted}}
	killed := done
	killed.Killed, killed.SentBefore = true, 3
	for _, restarted := range []scale.Life{done, killed} {
		report := scale.Report{Checks: scale.Judge(loops, done, done, restarted)}
		if got := checkKilledMidBatch(t, report, loop.BatchCap-300); got != restarted.Killed {
			t.Errorf("killed mid-batch read as %t, want %t: %+v", got, restarted.Killed, report.Checks)
		}
	}
}
