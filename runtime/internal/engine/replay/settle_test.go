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

func (r records) Runs(string) ([]store.Run, error) { return []store.Run{{ID: "run_1"}}, r.err("runs") }

const (
	bank   = "bank"
	onItem = "all/1.pay"
	itemOp = "op_item"
	pay    = "pay"
)

// updates keeps the outcomes written to a store.
type updates struct {
	store.Store
	wrote []store.Outcome
}

func (u *updates) UpdateOperation(_ string, outcome store.Outcome) error {
	u.wrote = append(u.wrote, outcome)
	return nil
}

func TestEveryParkedRunListsItsUnknownWritesWithWhatAPersonSupplies(t *testing.T) {
	needs := func(runID, path string) []string { return []string{runID + path} }
	found, err := replay.AllParked(records{open: []store.Operation{{ID: "op_1", Path: pay, Tool: bank}}}, needs)
	if err != nil || len(found) != 1 || !slices.Equal(found[0].Needs, []string{"run_1pay"}) {
		t.Fatalf("got %+v, %v", found, err)
	}
	for _, read := range []string{"runs", "open"} {
		if _, err := replay.AllParked(records{fails: read}, needs); !errors.Is(err, errDown) {
			t.Errorf("a failed read of %s gave %v", read, err)
		}
	}
}

func TestADoneWriteStaysDoneWhenAPersonSaysItDidNotHappen(t *testing.T) {
	cases := map[string]struct {
		status   string
		happened bool
		want     []string
	}{
		"happened":            {status: store.OpUnknown, happened: true, want: []string{store.OpDone}},
		"did not":             {status: store.OpUnknown, want: []string{store.OpFailed}},
		"done, they say not":  {status: store.OpDone},
		"done, they say what": {status: store.OpDone, happened: true, want: []string{store.OpDone}},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			u := &updates{}
			if err := replay.Settle(u, store.Operation{Status: one.status}, one.happened, "said"); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, outcome := range u.wrote {
				got = append(got, outcome.Status)
			}
			if !slices.Equal(got, one.want) {
				t.Errorf("wrote %v, want %v", got, one.want)
			}
		})
	}
}

func TestAWriteThatRunsAgainTakesItsOwnOperationAndNeverALoopItemsNeighbour(t *testing.T) {
	open := []store.Operation{{ID: "op_old", Path: pay}, {ID: itemOp, Path: onItem}}
	for name, one := range map[string]struct{ id, path, want string }{
		"under another id":  {id: "op_new", path: pay, want: "op_old"},
		"in a loop":         {id: itemOp, path: onItem, want: itemOp},
		"another loop item": {id: "op_new", path: onItem},
	} {
		got := ""
		if prior := replay.Prior(open, one.id, one.path); prior != nil {
			got = prior.ID
		}
		if got != one.want {
			t.Errorf("%s: got %q, want %q", name, got, one.want)
		}
	}
}

func TestAWriteThatWaitsForAPersonSaysWhatIsNotKnown(t *testing.T) {
	sentence, res := replay.Unanswered(&plan.Step{Tool: bank}, 2)
	if sentence != "the guard does not know whether bank took effect" ||
		res.Status != events.StatusParked || res.Attempt != 2 {
		t.Errorf("got %q, %+v", sentence, res)
	}
	sentence, res = replay.NotKept(store.Operation{Tool: bank, Status: store.OpDone, Attempt: 3})
	if sentence != "the guard does not know what bank answered: it was done and its answer was not kept" ||
		res.Status != events.StatusParked || res.Attempt != 3 || !res.NoFallback {
		t.Errorf("got %q, %+v", sentence, res)
	}
}
