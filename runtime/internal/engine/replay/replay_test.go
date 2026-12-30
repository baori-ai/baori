package replay_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/engine/replay"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
)

var errDown = errors.New("the store is down")

// records is a run's writes and steps as a store gives them, and the read that fails.
type records struct {
	open, done []store.Operation
	steps      []store.StepResult
	fails      string
}

func (r records) err(read string) error {
	if r.fails == read {
		return errDown
	}
	return nil
}

func (r records) Unresolved(string) ([]store.Operation, error) { return r.open, r.err("open") }
func (r records) Unanswered(string) ([]store.Operation, error) { return r.done, r.err("done") }

func (r records) LoadRun(string) (store.Run, []store.StepResult, error) {
	return store.Run{}, r.steps, r.err("steps")
}

func written(id, status string) store.Operation {
	return store.Operation{ID: id, Path: id, Tool: "issue-refund", Status: status}
}

func TestAPersonIsAskedOnlyForTheDoneWritesWhoseStepIsParked(t *testing.T) {
	got, err := replay.Unsettled(records{
		open: []store.Operation{written("lost", store.OpUnknown)},
		done: []store.Operation{written("old", store.OpDone), written("asked", store.OpDone)},
		steps: []store.StepResult{
			{Path: "old", Status: events.StatusDone}, {Path: "asked", Status: events.StatusParked},
		},
	}, "r1")
	if err != nil || len(got) != 2 || got[0].ID != "lost" || got[1].ID != "asked" {
		t.Fatalf("a person is asked for %+v (%v)", got, err)
	}
	if lost, done := replay.Unknown(got[0]), replay.Unknown(got[1]); !strings.Contains(lost, "took effect") ||
		!strings.Contains(done, "its answer was not kept") {
		t.Fatalf("the writes say %q and %q", lost, done)
	}
}

func TestAReadThatFailsIsSaid(t *testing.T) {
	for _, read := range []string{"open", "done", "steps"} {
		_, err := replay.Unsettled(records{done: []store.Operation{written("a", store.OpDone)}, fails: read}, "r1")
		if !errors.Is(err, errDown) {
			t.Errorf("with the %s read down the error is %v", read, err)
		}
	}
}

func TestAnAnswerThatCannotBeReadIsNoAnswer(t *testing.T) {
	for _, answer := range []string{"", "{"} {
		op := store.Operation{Status: store.OpDone, Answer: []byte(answer)}
		if _, answered := replay.Result(t.Context(), op); answered {
			t.Errorf("the answer %q was replayed", answer)
		}
	}
}

func TestADoneWriteGivesItsOwnAnswerAgainWithItsTrustAndCost(t *testing.T) {
	done := replay.Outcome(t.Context(), store.StepResult{Output: "sent", Untrusted: false, Cost: &events.Cost{}})
	op := store.Operation{Status: store.OpDone, Answer: done.Answer, Facts: done.Facts, Attempt: 2}
	res, answered := replay.Result(t.Context(), op)
	if !answered || done.Status != store.OpDone || res.Output != "sent" || res.Untrusted || res.Cost == nil ||
		res.Attempt != 2 {
		t.Fatalf("the write gives %+v (%v)", res, answered)
	}
	op.Facts = nil
	if old, _ := replay.Result(t.Context(), op); !old.Untrusted {
		t.Fatal("an answer an older guard kept is trusted")
	}
}
