package phasehwire_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

// approver is the person in the approvers file who holds approve-lessons.
const approver = "lina"

// momoRun is the run of Momo's every Momo tool call of a test is made from.
const momoRun = "run_momo"

// withApprovers gives the guard an approvers file in which Lina holds approve-lessons.
func withApprovers(t *testing.T) option {
	t.Helper()
	path := filepath.Join(t.TempDir(), "approvers.json")
	data := `{"format":1,"people":{"` + approver + `":{"roles":["approve-lessons"],"channels":{}}}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return func(_ *guard, in *phasehwire.Inputs) { in.People = approvers.File{Path: path} }
}

// startMomo keeps Momo's run, and an evidence run of the refund agent, in the run database.
func (g *guard) startMomo(t *testing.T) {
	t.Helper()
	for _, run := range []store.Run{
		{ID: momoRun, Agent: agentMomo, Tenant: tenant, Status: "running", Created: g.now},
		{ID: runOne, Agent: refund, Tenant: tenant, Status: "failed", Created: g.now},
	} {
		if err := g.store.CreateRun(run); err != nil {
			t.Fatal(err)
		}
	}
}

// propose proposes a lesson as Momo's run does, through lessons.propose, and gives its id.
func (g *guard) propose(t *testing.T, kind, path, text, target string) string {
	t.Helper()
	proposed := g.call(agentMomo, "lessons.propose", "write", lessonInput(kind, path, text, target))
	output, _ := proposed.output.(map[string]any)
	id, _ := output["id"].(string)
	if proposed.err != nil || id == "" {
		t.Fatalf("lessons.propose gave %v (%v)", proposed.output, proposed.err)
	}
	return id
}

// orderID is the knowledge lesson most tests propose.
const orderID = "Refunds over 50 need the order id."

// lessonInput is the input of lessons.propose for a lesson of the refund agent, its evidence one failed run.
func lessonInput(kind, path, text, target string) map[string]any {
	return map[string]any{
		keyAgent: refund, "kind": kind, "path": path, "text": text, "target": target, "expects": "fewer-failures",
		"evidence": map[string]any{"runs": []string{runOne}, "rationale": "the run failed without it"},
	}
}

// lesson reads a kept lesson.
func (g *guard) lesson(t *testing.T, id string) learning.Lesson {
	t.Helper()
	l, found, err := learntable.NewLessons(g.cases().D).Lesson(context.Background(), tenant, id)
	if err != nil || !found {
		t.Fatalf("lesson %s is not kept: %v", id, err)
	}
	return l
}

// approve answers a lesson's approval as Lina, signed in on the console, through the run database the server takes.
func (g *guard) approve(t *testing.T, id string) {
	t.Helper()
	l := g.lesson(t, id)
	approval, err := g.w.Store.Approval(l.Approval)
	if err != nil {
		t.Fatalf("lesson %s has no approval in the inbox: %v", id, err)
	}
	_, err = g.w.Store.AnswerApproval(approval.ID, store.Answer{
		By: approver, Person: approver, Decision: store.ApprovalApproved, Revision: approval.Revision, At: g.now,
		SignedInAt: g.now,
	})
	if err != nil {
		t.Fatalf("approving lesson %s: %v", id, err)
	}
}

// settle resumes Momo's run on the answer: lessons.answered moves the lesson to approved.
func (g *guard) settle(t *testing.T, id string) {
	t.Helper()
	if settled := g.call(agentMomo, "lessons.answered", "write", map[string]any{keyLesson: id}); settled.err != nil {
		t.Fatalf("lessons.answered of %s gave %v", id, settled.err)
	}
}

// apply resumes Momo's run on its answered lessons: lessons.apply writes them.
func (g *guard) apply(lessons ...string) called {
	return g.call(agentMomo, "lessons.apply", "write", map[string]any{"lessons": lessons})
}

// answered approves each lesson in the inbox, resumes Momo's run on the answers and applies them.
func (g *guard) answered(t *testing.T, ids ...string) called {
	t.Helper()
	for _, id := range ids {
		g.approve(t, id)
		g.settle(t, id)
	}
	applied := g.apply(ids...)
	if applied.err != nil {
		t.Fatalf("lessons.apply gave %v", applied.err)
	}
	return applied
}

// search is an agent's words search of a set, through the knowledge driver the engine holds.
func (g *guard) search(t *testing.T, set, words string) []kwire.Passage {
	t.Helper()
	found, err := g.know.Driver.SearchWords(context.Background(), kwire.Search{Tenant: tenant, Set: set, Words: words})
	if err != nil {
		t.Fatalf("searching %s gave %v", set, err)
	}
	return found
}

// livePassage says whether a search found one approved passage of the lesson, from the source when one is named.
func livePassage(found []kwire.Passage, source, lesson string) bool {
	if len(found) != 1 || found[0].Learning == nil {
		return false
	}
	p := found[0]
	return (source == "" || p.Source.Name == source) && p.Learning.State == hooks.StateApproved &&
		p.Learning.Lesson == lesson
}

// customs gives the custom events of a name on a run.
func (g *guard) customs(t *testing.T, run, name string) []map[string]any {
	t.Helper()
	all, err := g.store.Events(run, 0)
	if err != nil {
		t.Fatal(err)
	}
	var found []map[string]any
	for _, e := range all {
		if e.Type == events.TypeCustom && e.Name == name {
			found = append(found, e.Value)
		}
	}
	return found
}
