package scale_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/scale"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

const (
	madeLoop  = "made"
	totalLoop = "total"
	scaleSlow = "slow"
	scaleRun1 = "run_1"
)

func TestAC17TheScaleChecksFailARunThatDidNotEndOrTookTooLong(t *testing.T) {
	loops := []scale.Loop{{Path: madeLoop}}
	failed := scale.Life{Run: store.Run{Status: store.RunFailed}}
	done := scale.Life{Run: store.Run{Status: store.RunCompleted}}
	slow := scale.Life{Run: store.Run{Status: store.RunCompleted}, Took: scale.TimeLimit + 1}
	if c := scale.LanesCheck(nil, failed, done); c.Status != scale.Fail {
		t.Errorf("a failed in-order run: %+v", c)
	}
	if c := scale.LanesCheck(nil, done, slow); c.Status != scale.Fail || !strings.Contains(c.Reason, "more than") {
		t.Errorf("a slow run: %+v", c)
	}
	killedThenFailed := failed
	killedThenFailed.Killed = true
	if c := scale.RestartCheck(loops, done, killedThenFailed); c.Status != scale.Fail {
		t.Errorf("a run that failed after the restart: %+v", c)
	}
	if c := scale.ReduceCheck(loops, nil); c.Status != scale.Skipped {
		t.Errorf("no reduce: %+v", c)
	}
}

func TestAC17AcceptanceSixAndSevenAreSkippedWithoutAKillMidBatchOrAnOutsideActionBeforeIt(t *testing.T) {
	loops := []scale.Loop{{Path: madeLoop}}
	done := scale.Life{Run: store.Run{Status: store.RunCompleted}}
	for _, c := range scale.Judge(loops, done, done, done) {
		if (c.Acceptance == "6" || c.Acceptance == "7") &&
			(c.Status != scale.Skipped || !strings.Contains(c.Reason, "never killed mid-batch")) {
			t.Errorf("acceptance %s with no kill mid-batch: %+v", c.Acceptance, c)
		}
	}
	quiet := done
	quiet.Killed = true
	if c := scale.ActionsCheck(nil, quiet); c.Status != scale.Skipped ||
		!strings.Contains(c.Reason, "no outside action") {
		t.Errorf("acceptance 6 with no outside action before the kill: %+v", c)
	}
	if c := scale.RestartCheck(loops, done, quiet); c.Status != scale.Pass ||
		!strings.Contains(c.Reason, "killed mid-batch") {
		t.Errorf("acceptance 7 after a kill mid-batch: %+v", c)
	}
}

func TestAC18TheLoopsOfAPlanAreFoundOnceAndAnAgentWithNoneIsSkippedAcrossEveryCheck(t *testing.T) {
	steps := []plan.Step{
		{ID: "wrap", Kind: plan.KindSequence, Steps: []plan.Step{{ID: "made", Kind: plan.KindEach}}},
		{ID: totalLoop, Kind: plan.KindReduce, Steps: []plan.Step{{ID: "inner", Kind: plan.KindEach}}},
	}
	loops := scale.LoopsOf(steps, "")
	if len(loops) != 2 || loops[0].Path != "wrap.made" || loops[0].Reduce || !loops[1].Reduce {
		t.Errorf("loops %+v", loops)
	}
	checks := scale.SkippedAll("none")
	if len(checks) != 7 || checks[6].Acceptance != "20" || checks[0].Status != scale.Skipped {
		t.Errorf("skipped %+v", checks)
	}
}

func TestAC18AReduceThatGivesAnotherResultInLanesFailsAcceptanceFiveNamingIt(t *testing.T) {
	loops := []scale.Loop{{Path: madeLoop}, {Path: totalLoop, Reduce: true}}
	differ := map[string]string{totalLoop: "1"}
	ordered := scale.Life{Run: store.Run{Status: store.RunCompleted}, Loops: map[string]string{}}
	shuffled := scale.Life{Run: store.Run{Status: store.RunCompleted}, Loops: differ}
	for _, c := range scale.Judge(loops, ordered, shuffled, ordered) {
		if c.Acceptance == "5" && (c.Status != scale.Fail || !strings.Contains(c.Reason, totalLoop)) {
			t.Errorf("a reduce that differs in lanes: %+v", c)
		}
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
		{Name: events.NameWorkNearCeiling},
	}
	if got := scale.RepeatedActions(stream); len(got) != 1 || got[0] != "made/s1/create" {
		t.Errorf("repeated actions %v, want made/s1/create only: a retry under the same operation is one action", got)
	}
	check := scale.Judge([]scale.Loop{{Path: madeLoop}},
		scale.Life{Run: store.Run{Status: store.RunCompleted}}, scale.Life{Run: store.Run{Status: store.RunCompleted}},
		scale.Life{Run: store.Run{Status: store.RunCompleted}, Events: stream, Killed: true, SentBefore: 1})
	for _, c := range check {
		if (c.Acceptance == "6" || c.Acceptance == "16") &&
			(c.Status != scale.Fail || !strings.Contains(c.Reason, "repeated action")) {
			t.Errorf("acceptance %s: %+v", c.Acceptance, c)
		}
	}
}

type minter struct{}

func (minter) Mint(ref tickets.Ref) string { return "ticket/" + ref.Path }

func TestAC27ATicketAnswerGivenEarlyAndTwiceIsAppliedOnceAndALostOneFails(t *testing.T) {
	var mu sync.Mutex
	kept := map[string]bool{}
	early := &scale.EarlyAnswers{Tickets: map[string]any{"wait": map[string]any{"ok": true}}}
	early.Answer = func(ref tickets.Ref, _ any) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		first := !kept[ref.Path]
		kept[ref.Path] = true
		return first, nil
	}
	told := scale.MintTold{Minter: minter{}, Told: early.Mint}
	if got := told.Mint(tickets.Ref{RunID: scaleRun1, Path: "made/s1/wait"}); got != "ticket/made/s1/wait" {
		t.Errorf("the address %q", got)
	}
	_ = told.Mint(tickets.Ref{RunID: scaleRun1, Path: "unanswered"})
	early.Wait()
	done := scale.Life{Run: store.Run{Status: store.RunCompleted}, Answers: early.Given()}
	if len(done.Answers) != 2 || len(scale.LostAnswers(done)) != 0 {
		t.Errorf("answers %v lost %v", done.Answers, scale.LostAnswers(done))
	}
	waiting := scale.Life{Run: store.Run{Status: store.RunWaiting}, Answers: done.Answers}
	never := scale.Life{Run: store.Run{Status: store.RunCompleted}, Answers: []scale.TicketAnswer{{Path: scaleSlow}}}
	if got := scale.LostAnswers(waiting, never); len(got) != 2 {
		t.Errorf("lost early answers %v, want made/s1/wait and slow", got)
	}
	check := scale.HiddenCheck([]string{madeLoop}, []string{"made/s1/create"}, []string{scaleSlow}, done)
	if check.Status != scale.Fail || !strings.Contains(check.Reason, "lost early ticket answer at slow") ||
		!strings.Contains(check.Reason, "hidden dependency in loop made, repeated action at made/s1/create") {
		t.Errorf("acceptance 16: %+v", check)
	}
	if check := scale.HiddenCheck(nil, nil, nil, done); !strings.Contains(check.Reason, "applied once") {
		t.Errorf("acceptance 16 passed: %+v", check)
	}
}

func TestAC28AStepNearItsCeilingWarnsNamingItWithoutClaimingARead(t *testing.T) {
	near := store.Event{Name: events.NameWorkNearCeiling, Value: map[string]any{
		"step": map[string]any{"id": "fetch", "path": "made/s1/fetch"},
	}}
	life := scale.Life{Events: []store.Event{near, near, sent("made/s1/create", "op-1")}}
	warnings := scale.NearCeiling(life, life)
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
	got := scale.OutsideReads(steps, scale.LoopsOf(steps, ""))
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
	if got := scale.OutsideReads(steps, []scale.Loop{{Path: "bare"}}); len(got) != 0 {
		t.Errorf("a loop with no step warns %v", got)
	}
}
