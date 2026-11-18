package approval_test

import (
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func created() time.Time {
	return time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
}

func nudgeable(t *testing.T) *memory.Store {
	t.Helper()
	m := memory.New()
	approval := store.Approval{
		ID: "apr_1", RunID: "run_1", Path: "ask", Approvers: []string{"lead"}, Count: 1, Status: store.ApprovalPending,
		RemindAt: created().Add(4 * time.Hour), EscalateAt: created().Add(24 * time.Hour),
	}
	if err := m.CreateApproval(approval); err != nil {
		t.Fatalf("creating: %v", err)
	}
	return m
}

func nudged(t *testing.T, m *memory.Store, at time.Time) []string {
	t.Helper()
	_, marked, err := m.NudgeApproval("apr_1", at)
	if err != nil {
		t.Fatalf("nudging: %v", err)
	}
	return marked
}

func TestEachNudgeIsMarkedOnceWhenItComesDue(t *testing.T) {
	m := nudgeable(t)
	steps := []struct {
		at   time.Duration
		want []string
	}{
		{3 * time.Hour, []string{}},
		{4 * time.Hour, []string{store.NudgeRemind}},
		{5 * time.Hour, []string{}},
		{24 * time.Hour, []string{store.NudgeEscalate}},
		{48 * time.Hour, []string{}},
	}
	for _, step := range steps {
		if got := nudged(t, m, created().Add(step.at)); !slices.Equal(got, step.want) {
			t.Errorf("at %v: got %v, want %v", step.at, got, step.want)
		}
	}
}

func TestBothNudgesComeAtOnceWhenTheSweepIsLate(t *testing.T) {
	got := nudged(t, nudgeable(t), created().Add(30*time.Hour))
	if !slices.Equal(got, []string{store.NudgeRemind, store.NudgeEscalate}) {
		t.Errorf("got %v, want both", got)
	}
}

func TestAnAnsweredApprovalIsNotNudged(t *testing.T) {
	m := nudgeable(t)
	answer := store.Answer{By: "a", Slot: "lead", Decision: store.ApprovalApproved, Revision: 1, At: created()}
	if _, err := m.AnswerApproval("apr_1", answer); err != nil {
		t.Fatalf("answering: %v", err)
	}
	if got := nudged(t, m, created().Add(30*time.Hour)); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestAnUnknownApprovalIsNotFound(t *testing.T) {
	if _, _, err := memory.New().NudgeApproval("apr_none", created()); err == nil {
		t.Error("got no error, want not found")
	}
}

func remindedTwice(t *testing.T) *memory.Store {
	t.Helper()
	m := memory.New()
	approval := store.Approval{
		ID: "apr_1", RunID: "run_1", Path: "ask", Count: 1, Status: store.ApprovalPending,
		RemindAt: created().Add(24 * time.Hour), RemindAgainAt: created().Add(72 * time.Hour),
		EscalateAt: created().Add(120 * time.Hour),
	}
	if err := m.CreateApproval(approval); err != nil {
		t.Fatalf("creating: %v", err)
	}
	return m
}

func TestAC9TheSecondReminderIsMarkedOnceAsARemindNudge(t *testing.T) {
	m := remindedTwice(t)
	steps := []struct {
		at   time.Duration
		want []string
	}{
		{24 * time.Hour, []string{store.NudgeRemind}},
		{48 * time.Hour, []string{}},
		{72 * time.Hour, []string{store.NudgeRemind}},
		{73 * time.Hour, []string{}},
		{120 * time.Hour, []string{store.NudgeEscalate}},
	}
	for _, step := range steps {
		if got := nudged(t, m, created().Add(step.at)); !slices.Equal(got, step.want) {
			t.Errorf("at %v: got %v, want %v", step.at, got, step.want)
		}
	}
	held, err := m.Approval("apr_1")
	if err != nil || !held.Reminded || !held.RemindedAgain {
		t.Errorf("got reminded %v and again %v (%v), want both kept", held.Reminded, held.RemindedAgain, err)
	}
}

func TestAC9TwoRemindersDueAtOnceAreOneRemindNudge(t *testing.T) {
	got := nudged(t, remindedTwice(t), created().Add(96*time.Hour))
	if !slices.Equal(got, []string{store.NudgeRemind}) {
		t.Errorf("got %v, want one remind", got)
	}
}
