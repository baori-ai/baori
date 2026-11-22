package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/schema"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func proposalCardSchema(t *testing.T) *schema.Schema {
	t.Helper()
	data, err := os.ReadFile("../../../../packages/contract/schema/learning.json")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := schema.Compile("#/$defs/proposalCard", data)
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func asJSON(t *testing.T, value any) any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var read any
	if err := json.Unmarshal(data, &read); err != nil {
		t.Fatal(err)
	}
	return read
}

// @obligation AC-50
// TestAProposalIsAnApprovalWithAProposalCard proves a lesson is asked as a store.Approval naming approve-lessons,
// showing a valid proposal card, proposing its text and opening only the text to change, with no proposal table or
// inbox route beside it.
func TestAProposalIsAnApprovalWithAProposalCard(t *testing.T) {
	l := lessonOfPath(lessonID, learning.PathData)
	l.Proof = &learning.Proof{Passed: true, Exposing: []learning.CaseResult{{Run: runOne}}, Diff: "+ receipt"}
	approval := Proposal(l, approvalID, momoRun, "propose", now())
	if !slices.Equal(approval.Approvers, []string{approvers.ApproveLessons}) || approval.Count != 1 ||
		!slices.Equal(approval.CanChange, []string{TextField}) || approval.Proposed[TextField] != l.Text {
		t.Fatalf("the approval is %+v", approval)
	}
	if !approval.ExpiresAt.Equal(now().Add(Deadline)) || approval.Status != store.ApprovalPending {
		t.Errorf("the approval closes at %v as %s", approval.ExpiresAt, approval.Status)
	}
	if problems := proposalCardSchema(t).Validate(asJSON(t, approval.Shows)); len(problems) > 0 {
		t.Errorf("the card is not a proposal card: %v", problems)
	}
	plain := Proposal(lessonOfPath(lessonID, learning.PathTicket), approvalID, momoRun, "propose", now())
	if problems := proposalCardSchema(t).Validate(asJSON(t, plain.Shows)); len(problems) > 0 {
		t.Errorf("a card without proof is not a proposal card: %v", problems)
	}
	checkNothingBesideTheApprovals(t)
}

func checkNothingBesideTheApprovals(t *testing.T) {
	t.Helper()
	for _, table := range learntable.Tables() {
		if strings.Contains(table, "proposal") || strings.Contains(table, "inbox") {
			t.Errorf("a table %s stands beside the approvals", table)
		}
	}
	for _, pattern := range Patterns() {
		if strings.Contains(pattern, "approval") || strings.Contains(pattern, "proposal") ||
			strings.Contains(pattern, "inbox") {
			t.Errorf("a route %s stands beside the approval inbox", pattern)
		}
	}
}

// @obligation AC-43
// TestAProposalIsReachableInTheOneInbox proves the pending lesson approval is in the approvals list with its agent,
// reason and data, found without Momo's run id, and gone from it once answered.
func TestAProposalIsReachableInTheOneInbox(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	pending, err := w.answers.PendingApprovals()
	if err != nil || len(pending) != 1 {
		t.Fatalf("the inbox lists %v and %v", pending, err)
	}
	listed, _ := json.Marshal(map[string]any{"approvals": pending})
	for _, want := range []string{`"agent":"refund"`, `"reason":"three hand-overs"`, `"handOvers":3`} {
		if !strings.Contains(string(listed), want) {
			t.Errorf("the inbox answer %s lacks %s", listed, want)
		}
	}
	if _, err := w.answers.AnswerApproval(pending[0].ID, approve(ownerOmar)); err != nil {
		t.Fatal(err)
	}
	if after, _ := w.answers.PendingApprovals(); len(after) != 0 {
		t.Errorf("the answered proposal is still listed: %v", after)
	}
}

// @obligation AC-45
// TestDoubleAnswersApplyOnce proves a double submit, a retry after a timeout and two approvers together count once,
// so one knowledge write follows, and Momo's run resumes once, so a ticket lesson opens one ticket.
func TestDoubleAnswersApplyOnce(t *testing.T) {
	for _, path := range []learning.Path{learning.PathData, learning.PathTicket} {
		w := newWorld(t, lessonOfPath(lessonID, path))
		var wg sync.WaitGroup
		answerers := []string{ownerOmar, ownerOmar, "ada", ownerOmar}
		results := make(chan error, len(answerers))
		for _, by := range answerers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := w.answers.AnswerApproval(approvalID, approve(by))
				results <- err
			}()
		}
		wg.Wait()
		close(results)
		counted := 0
		for err := range results {
			switch {
			case err == nil:
				counted++
			case !errors.Is(err, store.ErrAlreadyAnswered):
				t.Errorf("a repeat was refused with %v", err)
			}
		}
		applied, _ := w.effects.counts()
		wantApplied := map[learning.Path]int{learning.PathData: 1, learning.PathTicket: 0}[path]
		held, _ := w.store.Approval(approvalID)
		if counted != 1 || applied != wantApplied || len(held.Answers) != 1 {
			t.Errorf("%s: %d answers counted, %d writes and %d answers kept", path, counted, applied, len(held.Answers))
		}
		if kept := w.answers.held.count(); kept != 0 {
			t.Errorf("%s: %d lesson locks are kept after every answer ended", path, kept)
		}
	}
}

func TestAFailedWriteLeavesTheProposalOpenForARetry(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	w.effects.fail = errors.New("the knowledge home is down")
	if _, err := w.answers.AnswerApproval(approvalID, approve(ownerOmar)); !errors.Is(err, ErrWriteFailed) {
		t.Fatalf("got %v, want the write failure", err)
	}
	held, _ := w.store.Approval(approvalID)
	if held.Status != store.ApprovalPending || len(held.Answers) != 0 {
		t.Fatalf("a failed write agreed the approval: %+v", held)
	}
	w.effects.fail = nil
	changed := approve(ownerOmar)
	changed.Change = map[string]any{TextField: "Refunds need a receipt"}
	if _, err := w.answers.AnswerApproval(approvalID, changed); err != nil {
		t.Fatalf("the retry gave %v", err)
	}
	if !contains(w.effects.applied, lessonID+":Refunds need a receipt:omar") {
		t.Errorf("the retry wrote %v", w.effects.applied)
	}
}

func TestAnExpiredProposalClosesAsNotAnswered(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	if _, done, err := w.answers.ExpireApproval(approvalID, now()); done || err != nil {
		t.Fatalf("an early expiry gave %v and %v", done, err)
	}
	expired, done, err := w.answers.ExpireApproval(approvalID, now().Add(Deadline))
	if !done || err != nil || expired.Status != store.ApprovalExpired {
		t.Fatalf("the expiry gave %+v, %v and %v", expired, done, err)
	}
	if _, settled := w.effects.counts(); settled != 1 {
		t.Errorf("the expired lesson was settled %d times", settled)
	}
	late := approve(ownerOmar)
	late.At = now().Add(Deadline)
	if _, err := w.answers.AnswerApproval(approvalID, late); err == nil {
		t.Error("a late answer was taken")
	}
	if applied, _ := w.effects.counts(); applied != 0 {
		t.Errorf("a late answer wrote %d times", applied)
	}
}

func TestLessonAnswersAreJudgedBeforeTheStore(t *testing.T) {
	w := newWorld(t, lessonOfPath(lessonID, learning.PathData))
	typed := approve(ownerOmar)
	typed.Unverified = true
	if _, err := w.answers.AnswerApproval(approvalID, typed); !errors.Is(err, approvers.ErrKeyAnswer) {
		t.Errorf("a typed name got %v", err)
	}
	if _, err := w.answers.AnswerApproval(approvalID, approve("fin")); !errors.Is(err, approvers.ErrNotLessonApprover) {
		t.Errorf("another role got %v", err)
	}
	_, err := w.answers.AnswerApproval(approvalID, approve("stranger"))
	if !errors.Is(err, approvers.ErrNotLessonApprover) {
		t.Errorf("a name the file does not hold got %v", err)
	}
	w.answers.TaughtBy = func(_ context.Context, _, _ string) ([]string, error) { return []string{ownerOmar}, nil }
	if _, err := w.answers.AnswerApproval(approvalID, approve(ownerOmar)); !errors.Is(err, approvers.ErrTaught) {
		t.Errorf("the teacher got %v", err)
	}
	if applied, settled := w.effects.counts(); applied != 0 || settled != 0 {
		t.Errorf("refused answers wrote %d and settled %d", applied, settled)
	}
}
