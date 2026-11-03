package memory_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const (
	lead    = "support-lead"
	finance = "finance"
)

func pendingApproval(t *testing.T, count int) *memory.Store {
	t.Helper()
	m := memory.New()
	err := m.CreateApproval(store.Approval{
		ID: "ap", Approvers: []string{lead, finance}, Count: count,
		CanChange: []string{"amount"}, Status: store.ApprovalPending,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return m
}

func approve(by, slot string) store.Answer {
	return store.Answer{By: by, Slot: slot, Decision: store.ApprovalApproved}
}

func TestASecondAnswerForTheSameSlotIsRefused(t *testing.T) {
	cases := []struct {
		name   string
		count  int
		second store.Answer
		want   error
	}{
		{"named slot taken", 2, approve("bo", lead), store.ErrAlreadyAnswered},
		{"same person other slot", 2, approve("sara", finance), store.ErrAlreadyAnswered},
		{"complete approval", 1, approve("bo", finance), store.ErrAlreadyAnswered},
		{"slot that does not exist", 2, approve("bo", "nobody"), store.ErrNoSuchSlot},
		{
			"field that may not change", 2,
			store.Answer{By: "bo", Decision: store.ApprovalApproved, Change: map[string]any{"orderId": "x"}},
			store.ErrNotChangeable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := pendingApproval(t, tc.count)
			if _, err := m.AnswerApproval("ap", approve("sara", lead)); err != nil {
				t.Fatalf("first answer: %v", err)
			}
			if _, err := m.AnswerApproval("ap", tc.second); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestWhenEverySlotIsFullAnAnswerWithoutASlotIsRefused(t *testing.T) {
	m := memory.New()
	err := m.CreateApproval(store.Approval{ID: "ap", Approvers: []string{lead}, Count: 2, Status: store.ApprovalPending})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := m.AnswerApproval("ap", approve("sara", "")); err != nil {
		t.Fatalf("first answer: %v", err)
	}
	if _, err := m.AnswerApproval("ap", approve("bo", "")); !errors.Is(err, store.ErrAlreadyAnswered) {
		t.Errorf("got %v, want ErrAlreadyAnswered", err)
	}
}

func TestTheAnswerThatReachesTheCountCompletesTheApproval(t *testing.T) {
	m := pendingApproval(t, 2)
	first, err := m.AnswerApproval("ap", approve("sara", ""))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Status != store.ApprovalPending || first.Answers[0].Slot != lead {
		t.Errorf("first answer: got %+v, want pending with the first open slot", first)
	}
	expectPending(t, m, 1)
	second, err := m.AnswerApproval("ap", approve("bo", ""))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if second.Status != store.ApprovalApproved || second.Answers[1].Slot != finance {
		t.Errorf("second answer: got %+v, want approved", second)
	}
	expectPending(t, m, 0)
}

func expectPending(t *testing.T, m *memory.Store, want int) {
	t.Helper()
	pending, err := m.PendingApprovals()
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if len(pending) != want {
		t.Errorf("pending: got %d, want %d", len(pending), want)
	}
}

func TestADeclineCompletesTheApprovalAtOnce(t *testing.T) {
	m := pendingApproval(t, 2)
	got, err := m.AnswerApproval("ap", store.Answer{By: "sara", Decision: store.ApprovalDeclined})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if got.Status != store.ApprovalDeclined {
		t.Errorf("got %s, want declined", got.Status)
	}
}

func TestApprovalErrorsAreSentinels(t *testing.T) {
	m := pendingApproval(t, 1)
	if _, err := m.AnswerApproval("nope", approve("sara", "")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown approval: got %v, want ErrNotFound", err)
	}
	if err := m.CreateApproval(store.Approval{ID: "ap"}); !errors.Is(err, store.ErrExists) {
		t.Errorf("repeat create: got %v, want ErrExists", err)
	}
}

func TestAnswersCrossTheApiAsCopies(t *testing.T) {
	m := pendingApproval(t, 2)
	change := map[string]any{"amount": 120.0}
	got, err := m.AnswerApproval("ap", store.Answer{By: "sara", Decision: store.ApprovalApproved, Change: change})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	got.Answers[0].Change["amount"] = 1.0
	pending, err := m.PendingApprovals()
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if amount := pending[0].Answers[0].Change["amount"]; amount != 120.0 {
		t.Errorf("got %v, want 120", amount)
	}
}
