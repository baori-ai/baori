package apply_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/apply/applytest"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	tenant   = "acme"
	set      = "policies"
	momoRun  = "run_momo"
	approver = "dana"
	agent    = "refund"
)

var errDown = errors.New("down")

func clock() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type approvals map[string]store.Approval

func (a approvals) Approval(id string) (store.Approval, error) {
	if found, ok := a[id]; ok {
		return found, nil
	}
	return store.Approval{}, errDown
}

type recorder struct {
	mu   sync.Mutex
	seen []events.Event
	err  error
}

func (r *recorder) Emit(_ context.Context, _ string, e events.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, e)
	return r.err
}

func (r *recorder) named(name string) []events.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	found := []events.Event{}
	for _, e := range r.seen {
		if e.Name == name {
			found = append(found, e)
		}
	}
	return found
}

type live struct {
	limits apply.Limits
	err    error
}

func (l live) Limits(context.Context, string, string) (apply.Limits, error) { return l.limits, l.err }

// prover passes, and notes for each proof whether any lesson text was already readable when it ran.
type prover struct {
	mu        sync.Mutex
	layer     *applytest.Layer
	texts     []string
	ran       int
	liveEarly bool
	fail      bool
}

func (p *prover) Prove(ctx context.Context, _ string, _ learning.Lesson, _ replay.Candidate) (learning.Proof, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ran++
	for _, text := range p.texts {
		if found, _ := p.layer.SearchWords(ctx, kwire.Search{Tenant: tenant, Set: set, Words: text}); len(found) > 0 {
			p.liveEarly = true
		}
	}
	return learning.Proof{Passed: !p.fail}, nil
}

type briefing struct {
	*learningtest.Tickets
	mu     sync.Mutex
	briefs []learning.Brief
	err    error
	lost   error
}

func (b *briefing) Find(ctx context.Context, lesson string) (learning.Ticket, bool, error) {
	if b.lost != nil {
		return learning.Ticket{}, false, b.lost
	}
	return b.Tickets.Find(ctx, lesson)
}

func (b *briefing) Create(ctx context.Context, brief learning.Brief) (learning.Ticket, error) {
	b.mu.Lock()
	b.briefs = append(b.briefs, brief)
	b.mu.Unlock()
	if b.err != nil {
		return learning.Ticket{}, b.err
	}
	return b.Tickets.Create(ctx, brief)
}

func (b *briefing) Briefs() []learning.Brief {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]learning.Brief{}, b.briefs...)
}

type world struct {
	lessons   *learningtest.Lessons
	approvals approvals
	layer     *applytest.Layer
	proofs    *prover
	tickets   *briefing
	cases     *learningtest.Cases
	events    *recorder
	deps      apply.Deps
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{
		lessons: learningtest.NewLessons(), approvals: approvals{}, layer: applytest.New(),
		tickets: &briefing{Tickets: learningtest.NewTickets("jira")}, cases: learningtest.NewCases(), events: &recorder{},
	}
	w.proofs = &prover{layer: w.layer}
	w.deps = apply.Deps{
		Lessons: w.lessons, Approvals: w.approvals, Layer: w.layer,
		Rewriter: rewrite.Rewriter{Layer: w.layer, Reader: w.layer, Proofs: w.proofs, Events: w.events},
		Replay:   replay.Replayer{Cases: w.cases}, Tickets: w.tickets, Events: w.events,
		Guard: apply.LimitCheck{Live: live{limits: apply.Limits{
			Grants: []string{"payments:read"}, Budget: 0.1, Thresholds: map[string]float64{"confidence": 0.8},
		}}},
		Now: clock,
	}
	return w
}

func lessonID(n int) string { return fmt.Sprintf("L-%02d", n) }

func textOf(n int) string { return fmt.Sprintf("Rule %d of refunds holds.", n) }

// propose keeps a lesson in a state, answered approved or declined on its own approval.
func (w *world) propose(t *testing.T, l learning.Lesson) {
	t.Helper()
	decision := store.ApprovalApproved
	if l.State == learning.StateRefused {
		decision = store.ApprovalDeclined
	}
	l.Approval = "ap_" + l.ID
	w.approvals[l.Approval] = store.Approval{ID: l.Approval, Status: decision, Answers: []store.Answer{
		{By: "someone", Decision: store.ApprovalDeclined}, {By: "dana@typed", Person: approver, Decision: decision},
	}}
	if err := w.lessons.Save(context.Background(), tenant, l); err != nil {
		t.Fatal(err)
	}
}

func knowledge(n int, state learning.State) learning.Lesson {
	return learning.Lesson{
		ID: lessonID(n), Agent: agent, AgentVersion: "1.0.0", Kind: learning.KindKnowledge, Path: learning.PathData,
		Text: textOf(n), Target: set, State: state, Fingerprint: "fp-" + lessonID(n),
		Evidence: learning.Evidence{Reason: "approver-changed", Runs: []string{"run_" + lessonID(n)}},
	}
}

func (w *world) apply(t *testing.T, req apply.Request) apply.Result {
	t.Helper()
	req.Tenant, req.Run = tenant, momoRun
	result, err := w.deps.Apply(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (w *world) live(t *testing.T, text string) bool {
	t.Helper()
	found, err := w.layer.SearchWords(context.Background(), kwire.Search{Tenant: tenant, Set: set, Words: text})
	if err != nil {
		t.Fatal(err)
	}
	return len(found) > 0
}

func (w *world) state(t *testing.T, id string) learning.State {
	t.Helper()
	l, _, err := w.lessons.Lesson(context.Background(), tenant, id)
	if err != nil {
		t.Fatal(err)
	}
	return l.State
}
