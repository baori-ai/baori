package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/runtenant"
)

// ErrWriteFailed marks an approval whose knowledge write failed: nothing was agreed, the entry is still waiting and
// the same answer may be given again.
var ErrWriteFailed = errors.New(
	"the approved lesson could not be written, so nothing was agreed; the entry is still waiting, try again",
)

// People finds the identity an answer names, with its roles; the approvers file is one.
type People interface {
	Person(name string) (approvers.Identity, bool, error)
}

// Applier writes an approved data lesson: its waiting entries become approved versions. It is keyed by the lesson id,
// so a second call for one lesson writes nothing new.
type Applier interface {
	Apply(ctx context.Context, tenant string, l learning.Lesson, approver string) error
}

// Settler moves a lesson to where its approval stands: approved, refused or not answered.
type Settler interface {
	Settle(ctx context.Context, tenant, lesson string, now time.Time) (learning.State, error)
}

// Answers is the run database with lesson answers judged and written, and expired lessons settled; every other call
// goes straight through. Apply, Settle and TaughtBy may be nil.
type Answers struct {
	store.Store
	Lessons  learning.LessonStore
	People   People
	Apply    Applier
	Settle   Settler
	TaughtBy func(ctx context.Context, tenant, lesson string) ([]string, error)
	Clock    func() time.Time
	held     *lessonLocks
}

// NewAnswers wraps a store.
func NewAnswers(a Answers) *Answers {
	a.held = &lessonLocks{held: map[string]*lessonLock{}}
	return &a
}

// lessonAnswer is one lesson answer read with what judging it needs.
type lessonAnswer struct {
	approval store.Approval
	run      store.Run
	tenant   string
	lesson   string
}

// AnswerApproval takes an answer. A lesson's answers are taken one at a time per lesson, so a double submit, a retry
// and two approvers together see one pending approval, and only the first is judged, written and agreed; the rest
// meet the store's refusal.
func (a *Answers) AnswerApproval(id string, answer store.Answer) (store.Approval, error) {
	found, ok, err := a.read(id)
	if err != nil {
		return store.Approval{}, err
	}
	if !ok {
		return a.Store.AnswerApproval(id, answer)
	}
	unlock := a.held.hold(found.lesson)
	defer unlock()
	found, _, err = a.read(id)
	if err != nil {
		return store.Approval{}, err
	}
	if open(found.approval, answer) {
		if err := a.judge(found, answer); err != nil {
			return store.Approval{}, err
		}
		if err := a.write(found, answer); err != nil {
			return store.Approval{}, err
		}
	}
	return a.Store.AnswerApproval(id, answer)
}

// ExpireApproval closes an approval past its deadline; a lesson's closes as not answered here, since its run stops
// and cannot settle it. An answered lesson is settled by Momo's run once it resumes.
func (a *Answers) ExpireApproval(id string, at time.Time) (store.Approval, bool, error) {
	expired, done, err := a.Store.ExpireApproval(id, at)
	if err != nil || !done {
		return expired, done, err
	}
	if found, ok, readErr := a.read(id); readErr == nil && ok {
		a.settle(found)
	}
	return expired, done, nil
}

func (a *Answers) read(id string) (lessonAnswer, bool, error) {
	approval, err := a.Approval(id)
	if err != nil || lessonOf(approval) == "" {
		return lessonAnswer{}, false, err
	}
	run, _, err := a.LoadRun(approval.RunID)
	if err != nil {
		return lessonAnswer{}, false, err
	}
	tenant := run.Tenant
	if tenant == "" {
		tenant = runtenant.Default
	}
	return lessonAnswer{approval: approval, run: run, tenant: tenant, lesson: lessonOf(approval)}, true, nil
}

// open says whether this answer can still count, so it is judged and written before the store takes it; one the
// store will refuse as answered, stale or late goes straight to that refusal.
func open(approval store.Approval, answer store.Answer) bool {
	late := !approval.ExpiresAt.IsZero() && !answer.At.Before(approval.ExpiresAt)
	return approval.Status == store.ApprovalPending && answer.Revision == approval.Revision && !late
}

func (a *Answers) judge(found lessonAnswer, answer store.Answer) error {
	who := approvers.Identity{Name: answer.By}
	if a.People != nil {
		person, known, err := a.People.Person(answer.By)
		if err != nil {
			return fmt.Errorf("reading the approvers: %w", err)
		}
		if known {
			who = person
		}
	}
	var taught []string
	if a.TaughtBy != nil {
		people, err := a.TaughtBy(context.Background(), found.tenant, found.lesson)
		if err != nil {
			return fmt.Errorf("reading who taught lesson %s: %w", found.lesson, err)
		}
		taught = people
	}
	_, err := approvers.LessonSlot(found.approval, who, answer, found.run.Actor, taught)
	return err
}

// write applies an approved data lesson before the approval is agreed, with the text as the approver left it.
func (a *Answers) write(found lessonAnswer, answer store.Answer) error {
	if a.Apply == nil || answer.Decision != store.ApprovalApproved {
		return nil
	}
	ctx := context.Background()
	l, known, err := a.Lessons.Lesson(ctx, found.tenant, found.lesson)
	if err != nil || !known || l.Path != learning.PathData {
		return err
	}
	if text, changed := answer.Change[TextField].(string); changed && text != "" {
		l.Text = text
	}
	if err := a.Apply.Apply(ctx, found.tenant, l, approvers.AuditOf(answer).Person); err != nil {
		return fmt.Errorf("%w: %w", ErrWriteFailed, err)
	}
	return nil
}

func (a *Answers) settle(found lessonAnswer) {
	if a.Settle == nil {
		return
	}
	now := time.Now
	if a.Clock != nil {
		now = a.Clock
	}
	_, _ = a.Settle.Settle(context.Background(), found.tenant, found.lesson, now())
}
