package memory_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	otherValue = "other"
	refundTool = "refund"
	secondOp   = "op2"
)

func pendingOp() store.Operation {
	return store.Operation{ID: "op", RunID: "a", Path: "w", Digest: "d", Status: store.OpPending, Attempt: 1}
}

func TestAChangedIntentUnderTheSameIdIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		change func(*store.Operation)
	}{
		{"digest", func(op *store.Operation) { op.Digest = otherValue }},
		{"run", func(op *store.Operation) { op.RunID = otherValue }},
		{"path", func(op *store.Operation) { op.Path = otherValue }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := memory.New()
			if err := m.CreateOperation(pendingOp()); err != nil {
				t.Fatalf("create: %v", err)
			}
			changed := pendingOp()
			tc.change(&changed)
			if err := m.CreateOperation(changed); !errors.Is(err, store.ErrDigestChanged) {
				t.Errorf("got %v, want ErrDigestChanged", err)
			}
		})
	}
}

func TestALaterAttemptMovesTheSameOperationOn(t *testing.T) {
	m := memory.New()
	first := pendingOp()
	if err := m.CreateOperation(first); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := m.UpdateOperation("op", store.Outcome{Status: store.OpFailed}); err != nil {
		t.Fatalf("update: %v", err)
	}
	second := pendingOp()
	second.Attempt = 2
	second.Status = store.OpSent
	if err := m.CreateOperation(second); err != nil {
		t.Fatalf("second attempt: %v", err)
	}
	got, err := m.Unresolved("a")
	if err != nil {
		t.Fatalf("unresolved: %v", err)
	}
	if len(got) != 1 || got[0].Attempt != 2 {
		t.Errorf("got %+v, want attempt 2 of one operation", got)
	}
}

func TestADoneOperationTakesNoFurtherAttemptOrAnswer(t *testing.T) {
	m := memory.New()
	if err := m.CreateOperation(pendingOp()); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := m.UpdateOperation("op", store.Outcome{Status: store.OpDone}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := m.CreateOperation(pendingOp()); !errors.Is(err, store.ErrSettled) {
		t.Errorf("new attempt: got %v, want ErrSettled", err)
	}
	if err := m.UpdateOperation("op", store.Outcome{Status: store.OpFailed}); !errors.Is(err, store.ErrSettled) {
		t.Errorf("second answer: got %v, want ErrSettled", err)
	}
}

func TestUpdatingAnUnknownOperationIsNotFound(t *testing.T) {
	err := memory.New().UpdateOperation("nope", store.Outcome{Status: store.OpSent})
	if !errors.Is(err, store.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestUnresolvedListsOnlyOperationsWithoutARecordedAnswer(t *testing.T) {
	cases := []struct {
		name   string
		status string
		want   int
	}{
		{"pending", store.OpPending, 0},
		{"sent", store.OpSent, 1},
		{"unknown", store.OpUnknown, 1},
		{"done", store.OpDone, 0},
		{"failed", store.OpFailed, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := memory.New()
			if err := m.CreateOperation(pendingOp()); err != nil {
				t.Fatalf("create: %v", err)
			}
			if err := m.UpdateOperation("op", store.Outcome{Status: tc.status}); err != nil {
				t.Fatalf("update: %v", err)
			}
			got, err := m.Unresolved("a")
			if err != nil {
				t.Fatalf("unresolved: %v", err)
			}
			if len(got) != tc.want {
				t.Errorf("got %d, want %d", len(got), tc.want)
			}
		})
	}
}

// @obligation AC-10
func TestAKeyIsClaimedByOneOperationEver(t *testing.T) {
	m := memory.New()
	cases := []struct {
		name string
		tool string
		key  string
		op   string
		want bool
	}{
		{"first claim", refundTool, "1042", "op1", true},
		{"same operation again", refundTool, "1042", "op1", true},
		{"second operation", refundTool, "1042", secondOp, false},
		{"third operation", refundTool, "1042", "op3", false},
		{"another key", refundTool, "1043", secondOp, true},
		{"another tool", "manual", "1042", secondOp, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.ClaimUnique(tc.tool, []string{tc.key}, tc.op)
			if err != nil {
				t.Fatalf("claim: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
