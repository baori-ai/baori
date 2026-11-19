package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/loop"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
	workerwire "github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	scaleSKU      = "sku"
	scaleTakes    = "it takes --addr"
	scaleRun1     = "run_1"
	scaleSlow     = "slow"
	scaleAgent    = "orders"
	scalePlanText = `{"plan":1,"agent":"orders","version":"1.0.0","input":{},"steps":[` +
		`{"id":"gather","kind":"code","step":"g"},` +
		`{"id":"made","kind":"each","reads":["gather.lines"],"itemKey":"sku","steps":[{"id":"create",` +
		`"kind":"tool","tool":"create-record","access":"write",` +
		`"idempotency":{"supported":true,"retention":"24h","scope":"account"}}]},` +
		`{"id":"total","kind":"reduce","reads":["gather.lines"],"start":{"total":0},` +
		`"steps":[{"id":"add","kind":"code","step":"a"}]}]}`
	noLoopPlan = `{"plan":1,"agent":"plain","version":"1.0.0","input":{},"steps":[` +
		`{"id":"gather","kind":"code","step":"g"}]}`
)

// answer is a worker's answer to one step.
type answer = workerwire.ExecuteResponse

// request is what the worker is asked for one step.
type request = workerwire.ExecuteRequest

// scaleWorker is the worker of the scale agent: items come from gather, each create answers the record it made, and
// a hidden worker keeps a count across items, as code with a secret dependency between items does.

// madeLoop is the path of the loop that makes each order in the scale plans.
const madeLoop = "made"

func scaleWorker(items int, hidden bool) *workertest.Stub {
	var mu sync.Mutex
	made := 0
	stub := workertest.New()
	stub.On("gather", workertest.Script{Execute: func(context.Context, workerwire.ExecuteRequest) (answer, error) {
		found := make([]any, items)
		for i := range found {
			found[i] = map[string]any{scaleSKU: fmt.Sprintf("s%04d", i), "n": float64(i + 1)}
		}
		return workerwire.ExecuteResponse{Output: map[string]any{leakyLines: found}}, nil
	}})
	stub.On("made.create", workertest.Script{Execute: func(_ context.Context, req request) (answer, error) {
		item, _ := req.Context["item"].(map[string]any)
		record := "r-" + fmt.Sprint(item[scaleSKU])
		if hidden {
			mu.Lock()
			made++
			record = fmt.Sprintf("r-%d", made)
			mu.Unlock()
		}
		return workerwire.ExecuteResponse{Output: map[string]any{"record": record}}, nil
	}})
	stub.On("total.add", workertest.Script{Execute: func(_ context.Context, req request) (answer, error) {
		item, _ := req.Context["item"].(map[string]any)
		carried, _ := req.Context["carried"].(map[string]any)
		total, _ := carried["total"].(float64)
		return workerwire.ExecuteResponse{Output: map[string]any{"total": total + item["n"].(float64)}}, nil
	}})
	return stub
}

// scaleOf runs guard scale on a project of the plan and the worker, and reads its report.
func scaleOf(t *testing.T, planText, agent string, stub *workertest.Stub, scaleFile string) scaleReport {
	t.Helper()
	inProject(t, "storage/\n")
	writeFile(t, ".baori/plans/"+agent+".json", planText)
	writeFile(t, ".baori/entries.json", routesOf())
	writeFile(t, "scale/"+agent+".json", scaleFile)
	worker := httptest.NewServer(stub.Handler())
	t.Cleanup(worker.Close)
	var out bytes.Buffer
	err := runScale(context.Background(), []string{
		"--worker=" + worker.URL, "--agent=" + agent, "--input=scale/" + agent + ".json", "--page-size=3",
	}, &out, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if err != nil {
		t.Fatalf("guard scale: %v", err)
	}
	var report scaleReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("the report %s: %v", out.String(), err)
	}
	return report
}

func statusOf(report scaleReport, acceptance string) scaleCheck {
	for _, check := range report.Checks {
		if check.Acceptance == acceptance {
			return check
		}
	}
	return scaleCheck{}
}

func TestAC17AC18AnHonestAgentPassesEveryScaleCheckItCanRunOnOneServerAndSaysWhyTheRestAreSkipped(t *testing.T) {
	report := scaleOf(t, scalePlanText, scaleAgent, scaleWorker(loop.BatchCap+20, false), `{"input":{}}`)
	for _, n := range []string{"4", "5", "6", "7", "16"} {
		if check := statusOf(report, n); check.Status != scalePass {
			t.Errorf("acceptance %s: %+v", n, check)
		}
	}
	if check := statusOf(report, "6"); !strings.Contains(check.Reason, "killed mid-batch after") {
		t.Errorf("acceptance 6 did not kill the guard mid-batch after an outside action: %+v", check)
	}
	for _, n := range []string{"8", "20"} {
		if check := statusOf(report, n); check.Status != scaleSkipped || check.Reason == "" {
			t.Errorf("acceptance %s should be skipped with a reason: %+v", n, check)
		}
	}
	want := []string{
		"loop made takes its items from code step gather (gather.lines), not from a connector read tool, " +
			"which cannot be sliced",
		"loop total takes its items from code step gather (gather.lines), not from a connector read tool, " +
			"which cannot be sliced",
	}
	if strings.Join(report.Warnings, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings %v", report.Warnings)
	}
}

func TestAC17AcceptanceSixAndSevenAreSkippedWithoutAKillMidBatchOrAnOutsideActionBeforeIt(t *testing.T) {
	loops := []scaleLoop{{path: madeLoop}}
	done := scaleLife{run: store.Run{Status: store.RunCompleted}}
	for _, c := range judge(loops, done, done, done) {
		if (c.Acceptance == "6" || c.Acceptance == "7") &&
			(c.Status != scaleSkipped || !strings.Contains(c.Reason, "never killed mid-batch")) {
			t.Errorf("acceptance %s with no kill mid-batch: %+v", c.Acceptance, c)
		}
	}
	quiet := done
	quiet.killed = true
	if c := actionsCheck(nil, quiet); c.Status != scaleSkipped || !strings.Contains(c.Reason, "no outside action") {
		t.Errorf("acceptance 6 with no outside action before the kill: %+v", c)
	}
	if c := restartCheck(loops, done, quiet); c.Status != scalePass || !strings.Contains(c.Reason, "killed mid-batch") {
		t.Errorf("acceptance 7 after a kill mid-batch: %+v", c)
	}
}

func TestAC26AnEachWhoseItemsSecretlyDependOnEachOtherFailsShuffledNamingTheLoop(t *testing.T) {
	report := scaleOf(t, scalePlanText, scaleAgent, scaleWorker(40, true), `{"input":{}}`)
	if check := statusOf(report, "4"); check.Status != scaleFail || !strings.Contains(check.Reason, "loop made") {
		t.Errorf("acceptance 4: %+v", check)
	}
	if check := statusOf(report, "16"); check.Status != scaleFail ||
		!strings.Contains(check.Reason, "hidden dependency in loop made") {
		t.Errorf("acceptance 16: %+v", check)
	}
	if check := statusOf(report, "5"); check.Status != scalePass {
		t.Errorf("the reduce beside it: %+v", check)
	}
}

func TestAC18AnAgentWithNoLoopIsSkippedWithItsReasonAndBadInputsAreRefused(t *testing.T) {
	report := scaleOf(t, noLoopPlan, "plain", scaleWorker(1, false), `{}`)
	if len(report.Checks) != 7 || statusOf(report, "4").Status != scaleSkipped {
		t.Errorf("an agent with no loop gave %+v", report.Checks)
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	for args, want := range map[string]string{
		"--agent=":                              "needs --agent",
		"--agent=ghost":                         "no plan of agent ghost",
		"--agent=plain --input=scale/none.json": "reading scale/none.json",
		"--agent=plain --input=.baori/entries.json --nope": scaleTakes,
	} {
		err := runScale(context.Background(), strings.Fields(args), &bytes.Buffer{}, logger)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("guard scale %s gave %v, want %q", args, err, want)
		}
	}
	writeFile(t, "scale/broken.json", "{")
	if err := runScale(context.Background(), []string{"--agent=plain", "--input=scale/broken.json"}, &bytes.Buffer{},
		logger); err == nil || !strings.Contains(err.Error(), "not a scale file") {
		t.Errorf("a broken scale file gave %v", err)
	}
	if _, err := scalePlan(t.TempDir(), "plain"); err == nil || !strings.Contains(err.Error(), "run baori build") {
		t.Errorf("no plans gave %v", err)
	}
}

func sent(path, operation string) store.Event {
	return store.Event{Name: events.NameWriteSent, Value: map[string]any{
		"step": &events.StepRef{ID: "create", Path: path}, "operationId": operation,
	}}
}

func TestAC29ALoopThatSendsAnOutsideActionTwiceAfterARestartFailsNamingTheAction(t *testing.T) {
	stream := []store.Event{
		sent("made/s1/create", "op-1"), sent("made/s2/create", "op-2"),
		sent("made/s2/create", "op-2"), sent("made/s1/create", "op-1b"),
	}
	if got := repeatedActions(stream); len(got) != 1 || got[0] != "made/s1/create" {
		t.Errorf("repeated actions %v, want made/s1/create only: a retry under the same operation is one action", got)
	}
	check := judge([]scaleLoop{{path: madeLoop}},
		scaleLife{run: store.Run{Status: store.RunCompleted}}, scaleLife{run: store.Run{Status: store.RunCompleted}},
		scaleLife{run: store.Run{Status: store.RunCompleted}, events: stream, killed: true, sentBefore: 1})
	for _, c := range check {
		if (c.Acceptance == "6" || c.Acceptance == "16") &&
			(c.Status != scaleFail || !strings.Contains(c.Reason, "repeated action")) {
			t.Errorf("acceptance %s: %+v", c.Acceptance, c)
		}
	}
}

func TestAC27ATicketAnswerGivenEarlyAndTwiceIsAppliedOnceAndALostOneFails(t *testing.T) {
	var mu sync.Mutex
	kept := map[string]bool{}
	early := &earlyAnswers{tickets: map[string]any{"wait": map[string]any{"ok": true}}}
	early.answer = func(ref tickets.Ref, _ any) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		first := !kept[ref.Path]
		kept[ref.Path] = true
		return first, nil
	}
	told := mintTold{Minter: ticketMinter{keys: func() [][]byte { return [][]byte{[]byte("k")} }}, told: early.mint}
	_ = told.Mint(tickets.Ref{RunID: scaleRun1, Path: "made/s1/wait"})
	_ = told.Mint(tickets.Ref{RunID: scaleRun1, Path: "unanswered"})
	early.wait()
	done := scaleLife{run: store.Run{Status: store.RunCompleted}, answers: early.given()}
	if len(done.answers) != 2 || len(lostAnswers(done)) != 0 {
		t.Errorf("answers %v lost %v", done.answers, lostAnswers(done))
	}
	waiting := scaleLife{run: store.Run{Status: store.RunWaiting}, answers: done.answers}
	never := scaleLife{run: store.Run{Status: store.RunCompleted}, answers: []ticketAnswer{{path: scaleSlow}}}
	if got := lostAnswers(waiting, never); len(got) != 2 {
		t.Errorf("lost early answers %v, want made/s1/wait and slow", got)
	}
	check := hiddenCheck(nil, nil, []string{scaleSlow}, done)
	if check.Status != scaleFail || !strings.Contains(check.Reason, "lost early ticket answer at slow") {
		t.Errorf("acceptance 16: %+v", check)
	}
	if check := hiddenCheck(nil, nil, nil, done); !strings.Contains(check.Reason, "applied once") {
		t.Errorf("acceptance 16 passed: %+v", check)
	}
}

func TestAC28AStepNearItsCeilingWarnsNamingItWithoutClaimingARead(t *testing.T) {
	near := store.Event{Name: events.NameWorkNearCeiling, Value: map[string]any{
		"step": map[string]any{"id": "fetch", "path": "made/s1/fetch"},
	}}
	life := scaleLife{events: []store.Event{near, near}}
	warnings := nearCeiling(life, life)
	if len(warnings) != 1 || warnings[0] != "step made/s1/fetch ran near its ceiling, which cannot be sliced" {
		t.Errorf("warnings %v", warnings)
	}
}

func TestAC28ALoopWhoseItemsDoNotComeFromAConnectorReadToolWarnsNamingItAndWhatItReads(t *testing.T) {
	steps := []plan.Step{
		{ID: "gather", Kind: plan.KindCode},
		{ID: "listed", Kind: plan.KindTool, Tool: "shop/list-orders"},
		{ID: "wrap", Kind: plan.KindSequence, Steps: []plan.Step{{ID: "asked", Kind: plan.KindAI}}},
		{ID: "byCode", Kind: plan.KindEach, Reads: []string{"gather.lines"}},
		{ID: "byInput", Kind: plan.KindReduce, Reads: []string{"input.orders"}},
		{ID: "byTool", Kind: plan.KindEach, Tool: "shop/list-orders"},
		{ID: "byReadStep", Kind: plan.KindEach, Reads: []string{"listed.items"}},
		{ID: "byAI", Kind: plan.KindEach, Reads: []string{"asked.list"}},
		{ID: "byNothing", Kind: plan.KindEach},
		{ID: "byElse", Kind: plan.KindEach, Reads: []string{"somewhere.list"}},
	}
	got := outsideReads(steps, scaleLoopsOf(steps, ""))
	tail := ", not from a connector read tool, which cannot be sliced"
	want := []string{
		"loop byCode takes its items from code step gather (gather.lines)" + tail,
		"loop byInput takes its items from the run input input.orders" + tail,
		"loop byAI takes its items from ai step asked (asked.list)" + tail,
		"loop byNothing takes its items from no list it names" + tail,
		"loop byElse takes its items from the context value somewhere.list" + tail,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := outsideReads(steps, []scaleLoop{{path: "bare"}}); len(got) != 0 {
		t.Errorf("a loop with no step warns %v", got)
	}
}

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
