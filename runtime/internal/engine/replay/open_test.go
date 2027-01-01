package replay_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/replay"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	begunPath = "pay.begun"
	itemPath  = "pay/a.sent"
	refundID  = "refund"
)

func TestAC31TheOpenWritesOfAGroupAreTheOnesUnderItWithNoEnd(t *testing.T) {
	saved := map[string]store.StepResult{
		"pay.ended": {Status: events.StatusFailed}, begunPath: {Status: store.StepRunning},
	}
	result := func(path string) (store.StepResult, bool) { res, ran := saved[path]; return res, ran }
	unsettled := []store.Operation{{Path: "pay.ended"}, {Path: begunPath}, {Path: itemPath}, {Path: "payout.sent"}}
	for group, want := range map[string][]string{
		"pay": {begunPath, itemPath}, "": {begunPath, itemPath, "payout.sent"}, "other": {},
	} {
		got := []string{}
		for _, op := range replay.Open(unsettled, result, group) {
			got = append(got, op.Path)
		}
		if !slices.Equal(got, want) {
			t.Errorf("under %q: got %v, want %v", group, got, want)
		}
	}
}

func TestAC31AGroupWaitsForAParkedWriteUnderItOnly(t *testing.T) {
	saved := map[string]store.StepResult{"pay.refund": {Status: events.StatusParked}, "look": {Status: events.StatusDone}}
	if !replay.Waits(saved, "pay") || !replay.Waits(saved, "") || replay.Waits(saved, "look") {
		t.Error("the parked write is not found under its group alone")
	}
}

// ran is a run's record as a store gives it, or not.
type ran struct {
	open      []store.Operation
	steps     []store.StepResult
	list, run error
}

func (r ran) Unresolved(string) ([]store.Operation, error) { return r.open, r.list }
func (ran) Unanswered(string) ([]store.Operation, error)   { return nil, nil }
func (r ran) LoadRun(string) (store.Run, []store.StepResult, error) {
	return store.Run{}, r.steps, r.run
}

func TestAC31ARunLeavesAWriteBehindUntilItsStepHasAnEnd(t *testing.T) {
	broken := errors.New("the store is down")
	sent := []store.Operation{{Path: refundID}}
	at := func(status string) []store.StepResult { return []store.StepResult{{Path: refundID, Status: status}} }
	reads := &plan.Plan{Steps: []plan.Step{{ID: "look", Access: "read"}}}
	writes := &plan.Plan{Steps: []plan.Step{{ID: refundID, Access: plan.AccessWrite}}}
	for name, tc := range map[string]struct {
		s    ran
		top  *plan.Plan
		want bool
	}{
		"nothing sent":         {ran{}, writes, false},
		"sent, no step saved":  {ran{open: sent}, writes, true},
		"sent, step ended":     {ran{open: sent, steps: at(events.StatusDone)}, writes, false},
		"sent, step parked":    {ran{open: sent, steps: at(events.StatusParked)}, writes, true},
		"nobody can say":       {ran{list: broken}, writes, true},
		"the steps are unread": {ran{open: sent, run: broken}, writes, true},
		"no write in the plan": {ran{list: broken}, reads, false},
	} {
		var told error
		got := replay.Leaves(tc.s, tc.top, "run_1", func(_, _ string, err error) { told = err })
		if got != tc.want || (told != nil) != tc.want {
			t.Errorf("%s: got %v, told %v", name, got, told)
		}
	}
}
