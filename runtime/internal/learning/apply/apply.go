// Package apply is what happens after a person answers Momo's lessons: approve first, then write. A lesson that
// changes what an agent knows (knowledge or memory) takes effect at approval: all approved knowledge lessons of one
// Momo run go into their set together through the rewrite guards, each memory lesson becomes a learned record, and
// the result is live at once when the checks pass, with no second confirmation. A lesson that changes the agent
// never writes anything: it leaves only as its one ticket, with its cases attached, through the ticket sender. A
// refused lesson never goes live and keeps a refused record. Every lesson, whatever its path, is checked again
// against the live agent here, and one that would widen a permission or a budget or lower a threshold is refused.
package apply

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	"github.com/baori-ai/baori/runtime/internal/store"
)

// The reasons a lesson is refused or skipped at apply.
const (
	ReasonRefused    = "refused by a person"
	ReasonWidens     = "widens a permission, budget or threshold, or lowers a threshold, against the live agent"
	ReasonUnknown    = "no such lesson"
	ReasonNotAnswer  = "the lesson has no approved answer"
	ReasonApplied    = "the lesson was applied already"
	ReasonNotPending = "the lesson is not waiting to be applied"
)

// Approvals gives an approval by its id; store.Store is one.
type Approvals interface {
	Approval(id string) (store.Approval, error)
}

// Deps is what apply reaches: the lessons, the approvals they were answered on, the hooks layer, the rewriter, the
// cases an agent lesson attaches, the ticket sender, the guard against the live agent, the run's events and a clock.
type Deps struct {
	Lessons   learning.LessonStore
	Approvals Approvals
	Layer     hooks.Layer
	Rewriter  rewrite.Rewriter
	Replay    replay.Replayer
	Tickets   learning.TicketSender
	Guard     Guard
	Events    rewrite.Emitter
	Now       func() time.Time
}

// Request is one Momo run's answered lessons and its proposed rewrite of each knowledge set.
type Request struct {
	Tenant   string
	Run      string
	Lessons  []string
	Rewrites []rewrite.Proposal
}

// Outcome is a lesson refused or skipped, and why.
type Outcome struct {
	Lesson string `json:"lesson"`
	Reason string `json:"reason"`
}

// Ticketed is the one ticket an agent change lesson left as.
type Ticketed struct {
	Lesson string `json:"lesson"`
	Key    string `json:"key,omitempty"`
	URL    string `json:"url,omitempty"`
	State  string `json:"state"`
}

// Result is what the approver gets: the summary of each knowledge set, where each memory lesson went, the tickets,
// the lessons refused, the lessons whose write failed and wait for a retry, and the lessons skipped.
type Result struct {
	Sets    []rewrite.Summary  `json:"sets"`
	Memory  []rewrite.Placed   `json:"memory"`
	Tickets []Ticketed         `json:"tickets"`
	Refused []Outcome          `json:"refused"`
	Failed  []rewrite.Unplaced `json:"failed"`
	Skipped []Outcome          `json:"skipped"`
}

// answered is an approved lesson with the person who approved it.
type answered struct {
	lesson   learning.Lesson
	approver string
}

// run is one Apply: its request, what it found and what it failed to keep.
type run struct {
	d       Deps
	req     Request
	result  Result
	refused []learning.Lesson
	errs    []error
}

// Apply applies the answered lessons of one Momo run and gives the result. A storage failure is returned after
// every other lesson was still applied.
func (d Deps) Apply(ctx context.Context, req Request) (Result, error) {
	r := &run{d: d, req: req, result: Result{
		Sets: []rewrite.Summary{}, Memory: []rewrite.Placed{}, Tickets: []Ticketed{}, Refused: []Outcome{},
		Failed: []rewrite.Unplaced{}, Skipped: []Outcome{},
	}}
	approved := r.guarded(ctx, r.sorted(ctx))
	knowledge, memory, tickets := split(approved)
	r.knowledge(ctx, knowledge)
	r.memory(ctx, memory)
	r.ticket(ctx, tickets)
	return r.result, errors.Join(r.errs...)
}

func (r *run) failed(err error) {
	r.errs = append(r.errs, err)
}

func (r *run) skip(lesson, reason string) {
	r.result.Skipped = append(r.result.Skipped, Outcome{Lesson: lesson, Reason: reason})
}

func (r *run) sorted(ctx context.Context) []answered {
	approved := []answered{}
	for _, id := range r.req.Lessons {
		l, found, err := r.d.Lessons.Lesson(ctx, r.req.Tenant, id)
		switch {
		case err != nil:
			r.failed(fmt.Errorf("reading lesson %s: %w", id, err))
		case !found:
			r.skip(id, ReasonUnknown)
		case l.State == learning.StateRefused:
			r.keepRefused(ctx, l, ReasonRefused)
		case l.State == learning.StateApplied:
			r.skip(id, ReasonApplied)
		case l.State != learning.StateApproved:
			r.skip(id, ReasonNotPending)
		default:
			if approver := r.approverOf(l); approver != "" {
				approved = append(approved, answered{lesson: l, approver: approver})
			}
		}
	}
	return approved
}

func (r *run) approverOf(l learning.Lesson) string {
	a, err := r.d.Approvals.Approval(l.Approval)
	if err != nil || a.Status != store.ApprovalApproved {
		r.skip(l.ID, ReasonNotAnswer)
		return ""
	}
	for i := len(a.Answers) - 1; i >= 0; i-- {
		if answer := a.Answers[i]; answer.Decision == store.ApprovalApproved {
			if answer.Person != "" {
				return answer.Person
			}
			return answer.By
		}
	}
	r.skip(l.ID, ReasonNotAnswer)
	return ""
}

func (r *run) keepRefused(ctx context.Context, l learning.Lesson, reason string) {
	r.refused = append(r.refused, l)
	r.result.Refused = append(r.result.Refused, Outcome{Lesson: l.ID, Reason: reason})
	held, err := r.d.Lessons.Refused(ctx, r.req.Tenant, l.Fingerprint)
	if err != nil || held {
		r.keep(err, "reading the refused record of %s", l.ID)
		return
	}
	r.keep(r.d.Lessons.Refuse(ctx, r.req.Tenant, learning.Refusal{
		Lesson: l.ID, Agent: l.Agent, Fingerprint: l.Fingerprint, Reason: reason, At: r.d.Now(),
	}), "keeping the refused record of %s", l.ID)
}

func (r *run) keep(err error, format, lesson string) {
	if err != nil {
		r.failed(fmt.Errorf(format+": %w", lesson, err))
	}
}

func (r *run) guarded(ctx context.Context, approved []answered) []answered {
	kept := []answered{}
	for _, a := range approved {
		widens, err := r.d.Guard.Widens(ctx, r.req.Tenant, a.lesson)
		if err != nil {
			r.failed(fmt.Errorf("checking lesson %s against the live agent: %w", a.lesson.ID, err))
			continue
		}
		if !widens {
			kept = append(kept, a)
			continue
		}
		moved, err := r.d.Lessons.SetState(ctx, r.req.Tenant, a.lesson.ID, learning.StateApproved, learning.StateRefused)
		r.keep(err, "refusing lesson %s", a.lesson.ID)
		if moved {
			r.keepRefused(ctx, a.lesson, ReasonWidens)
		}
	}
	return kept
}

func split(approved []answered) (knowledge, memory, tickets []answered) {
	for _, a := range approved {
		switch {
		case a.lesson.Path == learning.PathData && a.lesson.Kind == learning.KindKnowledge:
			knowledge = append(knowledge, a)
		case a.lesson.Path == learning.PathData && a.lesson.Kind == learning.KindMemory:
			memory = append(memory, a)
		default:
			tickets = append(tickets, a)
		}
	}
	return knowledge, memory, tickets
}
