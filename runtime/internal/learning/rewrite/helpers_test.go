package rewrite_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply/applytest"
	"github.com/baori-ai/baori/runtime/internal/learning/replay"
	"github.com/baori-ai/baori/runtime/internal/learning/rewrite"
)

const (
	l1         = "L-1"
	l2         = "L-2"
	refundsDoc = "refunds"
	termsDoc   = "terms"
	tenant     = "acme"
	set        = "policies"
	run        = "run_momo"
	approver   = "owner"
	digital    = "Digital goods are refunded within 14 days."
	shipping   = "Shipping is free above 50 euros."
	gifts      = "Gift cards are never refunded."
	oldText    = "Refunds go back to the card that paid."
	termsTxt   = "These terms are owned by the legal team."
)

var errDown = errors.New("down")

func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
}

func lessonOf(id, text string) learning.Lesson {
	return learning.Lesson{
		ID: id, Agent: "refund", AgentVersion: "1.0.0", Kind: learning.KindKnowledge, Path: learning.PathData,
		Text: text, Target: set, State: learning.StateApproved, Evidence: learning.Evidence{Runs: []string{"run_1"}},
	}
}

type prover struct {
	mu     sync.Mutex
	fail   bool
	err    error
	proved []replay.Candidate
}

func (p *prover) Prove(_ context.Context, _ string, _ learning.Lesson, c replay.Candidate) (learning.Proof, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.proved = append(p.proved, c)
	return learning.Proof{Passed: !p.fail, Diff: "run run_1\n+ x\n"}, p.err
}

type emitted struct {
	mu   sync.Mutex
	seen []events.Event
	err  error
}

func (e *emitted) Emit(_ context.Context, _ string, ev events.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seen = append(e.seen, ev)
	return e.err
}

type world struct {
	layer   *applytest.Layer
	proofs  *prover
	emitted *emitted
	r       rewrite.Rewriter
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{layer: applytest.New(), proofs: &prover{}, emitted: &emitted{}}
	w.layer.Connect(tenant, set, termsDoc, termsTxt)
	ctx := context.Background()
	old := rewrite.Doc{ID: refundsDoc, Text: oldText}
	if _, err := w.layer.StoreLearned(ctx, tenant, docOf(old), hooks.Provenance{
		Origin: hooks.OriginLearned, State: hooks.StateApproved, Lesson: "L-0",
	}); err != nil {
		t.Fatal(err)
	}
	w.r = rewrite.Rewriter{Layer: w.layer, Reader: w.layer, Proofs: w.proofs, Events: w.emitted}
	return w
}

func refOf(id string) hooks.EntryRef {
	return hooks.EntryRef{Tenant: tenant, Family: hooks.FamilyKnowledge, Set: set, Entry: id}
}

func (w *world) live(t *testing.T, words string) bool {
	t.Helper()
	found, err := w.layer.SearchWords(context.Background(), searchOf(words))
	if err != nil {
		t.Fatal(err)
	}
	return len(found) > 0
}

func (w *world) write(t *testing.T, signed rewrite.Signed, p *rewrite.Proposal) rewrite.Summary {
	t.Helper()
	summary, err := w.r.Write(context.Background(), rewrite.Request{
		Tenant: tenant, Set: set, Run: run, Approvers: map[string]string{l1: approver, l2: approver},
		Signed: signed, Proposal: p,
	})
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func (w *world) failedChecks() map[string]string {
	w.emitted.mu.Lock()
	defer w.emitted.mu.Unlock()
	found := map[string]string{}
	for _, ev := range w.emitted.seen {
		if ev.Name == events.NameLessonRewriteFailed {
			found[ev.Value["lesson"].(string)] = ev.Value["check"].(string)
		}
	}
	return found
}

func docOf(d rewrite.Doc) kwire.Document {
	return kwire.Document{Set: set, Source: rewrite.Source, Document: d.ID, Passages: []kwire.Passage{{Text: d.Text}}}
}

func searchOf(words string) kwire.Search {
	return kwire.Search{Tenant: tenant, Set: set, Words: words}
}
