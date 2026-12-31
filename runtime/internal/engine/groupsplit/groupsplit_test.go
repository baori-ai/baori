package groupsplit_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/groupsplit"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

const (
	split  = "split"
	armed  = "armed"
	failed = "failed"
)

func now() time.Time {
	return time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
}

func boundary(left time.Duration, top *plan.Plan, path string) *groupsplit.Boundary[string] {
	end := time.Time{}
	if left > 0 {
		end = now().Add(left)
	}
	return groupsplit.New(groupsplit.Options[string]{
		End: end, Now: now, Split: split,
		Arm: func() string { return armed }, Top: top, Path: path,
	})
}

// AC-27 (LW-09): the first child of a group always starts; a later one starts only with a minute or more left, and on
// a server with no invocation end it always starts.
func TestAC27AChildStartsFirstOrWithAMinuteLeft(t *testing.T) {
	low := boundary(59*time.Second, nil, "")
	if low.Due() || !low.Due() {
		t.Error("with 59 s left the first child must start and the second must not")
	}
	plenty := boundary(time.Minute, nil, "")
	if first, second := plenty.Due(), plenty.Due(); first || second {
		t.Error("with a minute left every child starts")
	}
	server := boundary(0, nil, "")
	if first, second := server.Due(), server.Due(); first || second {
		t.Error("a server with no invocation end split")
	}
}

// AC-27 (LW-09): steps run one at a time until one ends them, and a child due not to start gives the split outcome.
func TestAC27StepsRunOneAtATimeAndStopAtTheSplitOrAnEnding(t *testing.T) {
	ran := []string{}
	run := func(one []string) string {
		ran = append(ran, one...)
		if one[0] == failed {
			return failed
		}
		return ""
	}
	if got := groupsplit.Steps(boundary(time.Hour, nil, ""), []string{"a", "b"}, run); got != "" || len(ran) != 2 {
		t.Errorf("with time left the steps gave %q after %v", got, ran)
	}
	ran = nil
	if got := groupsplit.Steps(boundary(time.Hour, nil, ""), []string{failed, "b"}, run); got != failed || len(ran) != 1 {
		t.Errorf("an ending step gave %q after %v", got, ran)
	}
	ran = nil
	if got := groupsplit.Steps(boundary(30*time.Second, nil, ""), []string{"a", "b"}, run); got != split ||
		strings.Join(ran, ",") != "a" {
		t.Errorf("a low invocation gave %q after %v", got, ran)
	}
}

// AC-28 (LW-09): only the outermost splitting group arms the continue wake, and only for the split outcome; a split
// under a parallel, forEach, reduce or sub-agent step goes up unchanged, while a sequence passes it on.
func TestAC28OnlyTheOutermostGroupArmsTheContinueWake(t *testing.T) {
	top := &plan.Plan{Steps: []plan.Step{
		{ID: "seq", Kind: plan.KindSequence, Steps: []plan.Step{{ID: "agent", Kind: plan.KindAgent}}},
		{ID: "both", Kind: plan.KindParallel, Steps: []plan.Step{{ID: "loop", Kind: plan.KindEach}}},
		{ID: "sum", Kind: plan.KindReduce, Steps: []plan.Step{{ID: "inner", Kind: plan.KindAgent}}},
	}}
	cases := map[string]bool{
		"both": true, "seq.agent": true, "both.loop": false, "sum/k1.inner": false, "both.gone": false,
	}
	for path, outermost := range cases {
		if got := groupsplit.Outermost(top, path); got != outermost {
			t.Errorf("%s outermost %t, want %t", path, got, outermost)
		}
	}
	if got := boundary(time.Hour, top, "both").Ended(split); got != armed {
		t.Errorf("the outermost group's split gave %q", got)
	}
	if got := boundary(time.Hour, top, "both.loop").Ended(split); got != split {
		t.Errorf("a nested group's split gave %q", got)
	}
	if got := boundary(time.Hour, top, "both").Ended(failed); got != failed {
		t.Errorf("an ending gave %q", got)
	}
}

// AC-28 (LW-09): children running at once keep the first outcome that ended the group; the zero outcome goes on.
func TestAC28FirstKeepsTheFirstEndingOfChildrenRunningAtOnce(t *testing.T) {
	var ended groupsplit.First[string]
	if _, stopped := ended.Ended(); stopped || !ended.Next("") {
		t.Fatal("a group with no ending stopped")
	}
	if ended.Next(split) || ended.Next(failed) {
		t.Error("an ending went on")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { ended.Next(failed) })
	}
	wg.Wait()
	if got, stopped := ended.Ended(); !stopped || got != split {
		t.Errorf("the group ended with %q %t, want the first ending", got, stopped)
	}
}

// A child boundary that cannot tell whether a sibling ended the group starts no child and splits, so the next
// invocation asks again.
//
// @obligation AC-31
func TestAC31AChildBoundaryThatCannotReadItsSiblingsStartsNoChild(t *testing.T) {
	b := groupsplit.New(groupsplit.Options[string]{
		Now: now, Split: split, Stop: failed, Stopped: func() (bool, error) { return false, errors.New("the store is down") },
	})
	ran := false
	if got := groupsplit.Run(b, func() string { ran = true; return "" }); got != split || ran {
		t.Errorf("a boundary that cannot read gave %q and ran its child %t", got, ran)
	}
}

// AC-14 (SV-23): a child boundary whose sibling branch ended the group does not start the child and gives the stop
// outcome, before any time check.
func TestAC14AChildBoundaryStopsWhenASiblingBranchEndedTheGroup(t *testing.T) {
	ended := false
	b := groupsplit.New(groupsplit.Options[string]{
		Now: now, Split: split, Stop: failed, Stopped: func() (bool, error) { return ended, nil },
	})
	ran := []string{}
	run := func(one []string) string {
		ran = append(ran, one...)
		ended = true
		return ""
	}
	if got := groupsplit.Steps(b, []string{"a", "b"}, run); got != failed || strings.Join(ran, ",") != "a" {
		t.Errorf("a sibling's ending gave %q after %v, want the stop after the first child", got, ran)
	}
}
