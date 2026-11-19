package stepplan_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/stepplan"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestStepplanReadsAGateAndItsGroups(t *testing.T) {
	gate := plan.Step{ID: "g", Kind: plan.KindGate, Condition: &plan.Condition{Reads: []string{"a"}}}
	if got := stepplan.DeclaredReads(&gate); len(got) != 1 || stepplan.DeclaredReads(&plan.Step{}) != nil {
		t.Fatalf("declared reads %v", got)
	}
	group := plan.Step{ID: "p", Kind: plan.KindParallel, Steps: []plan.Step{gate}}
	agent := plan.Step{ID: "x", Kind: plan.KindAgent, Plan: &plan.Plan{Steps: []plan.Step{gate}}}
	if !stepplan.IsContainer(group.Kind) || stepplan.IsContainer(plan.KindTool) {
		t.Error("containers are parallel and sequence")
	}
	if !stepplan.HoldsGate(&group) || !stepplan.HoldsGate(&agent) || stepplan.HoldsGate(&plan.Step{}) {
		t.Error("a group holds the gates under it")
	}
	if !stepplan.HoldsGateOrFallback(&gate) || stepplan.HoldsGateOrFallback(&plan.Step{ID: "t"}) {
		t.Error("a gate holds itself")
	}
}

func TestStepplanTriesAndTimeouts(t *testing.T) {
	plain := plan.Step{Timeout: plan.Duration{Value: time.Second}}
	retried := plan.Step{Retry: &plan.Retry{Tries: 3, Timeout: plan.Duration{Value: time.Minute, Text: "1m"}}}
	if stepplan.Tries(&plain) != 1 || stepplan.Tries(&retried) != 3 {
		t.Error("tries")
	}
	if stepplan.Timeout(&plain) != time.Second || stepplan.Timeout(&retried) != time.Minute {
		t.Error("timeouts")
	}
	ctx, cancel := stepplan.WithTimeout(context.Background(), &plain)
	defer cancel()
	if _, ok := ctx.Deadline(); !ok {
		t.Error("a timeout bounds the try")
	}
	open, stop := stepplan.WithTimeout(context.Background(), &plan.Step{})
	defer stop()
	if _, ok := open.Deadline(); ok {
		t.Error("no timeout bounds nothing")
	}
}

func TestStepplanUnwrapsAndJudges(t *testing.T) {
	s := plan.Step{ID: "s", Unwrap: "v"}
	if got, err := stepplan.Unwrap(&s, map[string]any{"v": 1}); err != nil || got != 1 {
		t.Errorf("unwrap %v %v", got, err)
	}
	if _, err := stepplan.Unwrap(&s, "x"); err == nil {
		t.Error("a missing field is an error")
	}
	if got, _ := stepplan.Unwrap(&plan.Step{}, 2); got != 2 {
		t.Error("no unwrap keeps the output")
	}
	if stepplan.Unordered(nil) != nil {
		t.Error("no answer changed nothing")
	}
	if !stepplan.Final(store.RunCompleted) || stepplan.Final(store.RunWaiting) {
		t.Error("final statuses")
	}
	if got := (stepplan.RandomIDs{}).Hex(4); len(got) != 8 {
		t.Errorf("hex %q", got)
	}
}

func TestStepplanReadsAWaitForAndUntil(t *testing.T) {
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	five := plan.Step{ID: "w", Kind: plan.KindWait, For: plan.Duration{Value: 5 * time.Minute, Text: "5m"}}
	got, err := stepplan.Wait(&five, "w", now)
	if err != nil || got.Length != 5*time.Minute || got.Value["for"] != "5m" || got.Text != "5m" {
		t.Errorf("for: got %+v, %v", got, err)
	}
	until := plan.Step{ID: "u", Kind: plan.KindWait, Until: "2026-11-18T10:00:00Z"}
	got, err = stepplan.Wait(&until, "u", now)
	if err != nil || got.Length != time.Hour || got.Value["until"] != now.Add(time.Hour).UnixMilli() {
		t.Errorf("until: got %+v, %v", got, err)
	}
	for _, bad := range []plan.Step{{ID: "b", Until: "noon"}, {ID: "n"}} {
		if _, err := stepplan.Wait(&bad, bad.ID, now); err == nil {
			t.Errorf("%s: got no error", bad.ID)
		}
	}
}

func TestUnorderedGivesNoFieldsForNoAnswer(t *testing.T) {
	if stepplan.Unordered(nil) != nil {
		t.Fatal("no answer gave fields")
	}
	if got := stepplan.Unordered(&store.Approval{}); len(got) != 0 {
		t.Fatalf("an answer that changed nothing gave %v", got)
	}
}

func sized(size int) string { return strings.Repeat("a", size) }

func TestANewRunDrawsItsIdsAndStartsItsOwnThread(t *testing.T) {
	created := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	fresh := stepplan.NewRun(sized, stepplan.Fresh{Agent: "refund", Mode: "live", Created: created, Worker: 2})
	want := store.Run{
		ID: "run_" + sized(stepplan.IDSize), Agent: "refund", ThreadID: "thread_" + sized(stepplan.IDSize), Mode: "live",
		Status: store.RunRunning, TraceID: sized(stepplan.TraceSize), RootSpan: sized(stepplan.SpanSize),
		Created: created, Worker: 2,
	}
	if !reflect.DeepEqual(fresh, want) {
		t.Fatalf("a fresh run is %+v", fresh)
	}
}

func TestANewRunJoinsItsThreadAndIsQueuedOnlyWhenAsked(t *testing.T) {
	joined := stepplan.NewRun(sized, stepplan.Fresh{Thread: "thread_x", Queued: true, Entry: "chat"})
	if joined.ThreadID != "thread_x" || joined.Status != store.RunQueued || joined.Entry != "chat" {
		t.Fatalf("a queued run on a thread is %+v", joined)
	}
}
