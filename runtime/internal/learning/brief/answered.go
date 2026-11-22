package brief

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// Approvals is where an approval is read; the run database store is one.
type Approvals interface {
	Approval(id string) (store.Approval, error)
}

// ErrNoLesson marks an id that names no lesson, or a lesson whose proposal is not open.
var ErrNoLesson = errors.New("no lesson with an open proposal has that id")

// Answerer settles a lesson from the approval that carries its proposal.
type Answerer struct {
	Lessons   learning.LessonStore
	Approvals Approvals
}

// Settle moves a lesson to where its approval stands at now: approved when approved, refused (and kept by its
// fingerprint, never proposed again) when declined, and not answered when the deadline passed with no answer, which
// keeps no refusal. A pending approval leaves the lesson as it is. It gives the state the lesson is in after.
func (a Answerer) Settle(ctx context.Context, tenant, lesson string, now time.Time) (learning.State, error) {
	l, found, err := a.Lessons.Lesson(ctx, tenant, lesson)
	if err != nil {
		return "", fmt.Errorf("reading lesson %s: %w", lesson, err)
	}
	if !found || (l.State != learning.StateProposed && l.State != learning.StateWaiting) {
		return "", fmt.Errorf("%w: %s", ErrNoLesson, lesson)
	}
	approval, err := a.Approvals.Approval(l.Approval)
	if err != nil {
		return "", fmt.Errorf("reading the approval of lesson %s: %w", lesson, err)
	}
	switch {
	case approval.Status == store.ApprovalApproved:
		return a.move(ctx, tenant, l, learning.StateApproved)
	case approval.Status == store.ApprovalDeclined:
		return a.refuse(ctx, tenant, l, approval, now)
	case approval.Status == store.ApprovalExpired, pastDeadline(approval, now):
		return a.move(ctx, tenant, l, learning.StateNotAnswered)
	}
	return l.State, nil
}

func pastDeadline(approval store.Approval, now time.Time) bool {
	return approval.Status == store.ApprovalPending && !approval.ExpiresAt.IsZero() && !now.Before(approval.ExpiresAt)
}

func (a Answerer) move(
	ctx context.Context, tenant string, l learning.Lesson, to learning.State,
) (learning.State, error) {
	if _, err := a.Lessons.SetState(ctx, tenant, l.ID, l.State, to); err != nil {
		return "", fmt.Errorf("moving lesson %s to %s: %w", l.ID, to, err)
	}
	return to, nil
}

func (a Answerer) refuse(
	ctx context.Context, tenant string, l learning.Lesson, approval store.Approval, now time.Time,
) (learning.State, error) {
	reason := "declined"
	if n := len(approval.Answers); n > 0 && approval.Answers[n-1].Comment != "" {
		reason = approval.Answers[n-1].Comment
	}
	refusal := learning.Refusal{Lesson: l.ID, Agent: l.Agent, Fingerprint: l.Fingerprint, Reason: reason, At: now}
	if err := a.Lessons.Refuse(ctx, tenant, refusal); err != nil {
		return "", fmt.Errorf("keeping the refusal of lesson %s: %w", l.ID, err)
	}
	return a.move(ctx, tenant, l, learning.StateRefused)
}
