package apply_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/apply"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func memoryLesson(n int, target string) learning.Lesson {
	l := knowledge(n, learning.StateApproved)
	l.Kind, l.Target = learning.KindMemory, target
	return l
}

func customerKey() memwire.Key {
	return memwire.Key{Tenant: tenant, Memory: "customers", SubjectKind: "customer", SubjectDigest: "d1"}
}

// TestAMemoryLessonBecomesALiveLearnedRecord writes a memory lesson beside the fields a record holds.
func TestAMemoryLessonBecomesALiveLearnedRecord(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if _, err := w.layer.Put(ctx, memwire.Put{Key: customerKey(), Body: memwire.Body{
		Fields: map[string]any{"name": "sealed"},
	}}, hooks.Provenance{Origin: hooks.OriginRun, State: hooks.StateApproved}); err != nil {
		t.Fatal(err)
	}
	w.propose(t, memoryLesson(1, "customers|customer|d1|tone"))
	w.propose(t, memoryLesson(2, "customers|customer|d2"))
	w.propose(t, memoryLesson(3, "not a target"))
	result := w.apply(t, apply.Request{Lessons: []string{lessonID(1), lessonID(2), lessonID(3)}})
	if len(result.Memory) != 2 || result.Memory[0].Version != 3 || len(result.Failed) != 1 {
		t.Fatalf("the result is %+v", result)
	}
	record, _, _ := w.layer.Get(ctx, customerKey())
	if record.Body.Fields["tone"] != textOf(1) || record.Body.Fields["name"] != "sealed" {
		t.Errorf("the record holds %+v", record.Body.Fields)
	}
	other, _, _ := w.layer.Get(ctx, memwire.Key{
		Tenant: tenant, Memory: "customers", SubjectKind: "customer",
		SubjectDigest: "d2",
	})
	if other.Body.Fields[apply.DefaultField] != textOf(2) {
		t.Errorf("the default field holds %+v", other.Body.Fields)
	}
}

// TestAMemoryWriteThatFailsWaitsForARetry fails a put and an approval of a memory lesson.
func TestAMemoryWriteThatFailsWaitsForARetry(t *testing.T) {
	w := newWorld(t)
	w.propose(t, memoryLesson(1, "customers|customer|d1"))
	w.propose(t, memoryLesson(2, "customers|customer|d2"))
	w.layer.FailStore[hooks.MemoryEntry("customers", "customer", "d1")] = true
	w.layer.FailApprove[hooks.MemoryEntry("customers", "customer", "d2")] = true
	result := w.apply(t, apply.Request{Lessons: []string{lessonID(1), lessonID(2)}})
	if len(result.Failed) != 2 || len(result.Memory) != 0 || w.state(t, lessonID(2)) != learning.StateApproved {
		t.Fatalf("the result is %+v", result)
	}
}

// TestLessonsThatCannotBeAppliedAreSkippedWithTheirReason covers every lesson apply leaves alone.
func TestLessonsThatCannotBeAppliedAreSkippedWithTheirReason(t *testing.T) {
	w := newWorld(t)
	w.propose(t, knowledge(1, learning.StateProposed))
	w.propose(t, knowledge(2, learning.StateApproved))
	w.approvals["ap_"+lessonID(2)] = store.Approval{Status: store.ApprovalPending}
	w.propose(t, knowledge(3, learning.StateApproved))
	w.approvals["ap_"+lessonID(3)] = store.Approval{Status: store.ApprovalApproved}
	lost := knowledge(4, learning.StateApproved)
	if err := w.lessons.Save(context.Background(), tenant, lost); err != nil {
		t.Fatal(err)
	}
	result := w.apply(t, apply.Request{Lessons: []string{lessonID(1), lessonID(2), lessonID(3), lessonID(4), "L-99"}})
	want := map[string]string{
		lessonID(1): apply.ReasonNotPending, lessonID(2): apply.ReasonNotAnswer, lessonID(3): apply.ReasonNotAnswer,
		lessonID(4): apply.ReasonNotAnswer, "L-99": apply.ReasonUnknown,
	}
	if len(result.Skipped) != len(want) {
		t.Fatalf("skipped %+v", result.Skipped)
	}
	for _, s := range result.Skipped {
		if want[s.Lesson] != s.Reason {
			t.Errorf("lesson %s was skipped for %q, want %q", s.Lesson, s.Reason, want[s.Lesson])
		}
	}
}

// brokenLessons fails the calls it is told to fail.
type brokenLessons struct {
	*learningtest.Lessons
	read, move, refused, refuse bool
}

func (b brokenLessons) Lesson(ctx context.Context, tenant, id string) (learning.Lesson, bool, error) {
	if b.read {
		return learning.Lesson{}, false, errDown
	}
	return b.Lessons.Lesson(ctx, tenant, id)
}

func (b brokenLessons) SetState(ctx context.Context, tenant, id string, from, to learning.State) (bool, error) {
	if b.move {
		return false, errDown
	}
	return b.Lessons.SetState(ctx, tenant, id, from, to)
}

func (b brokenLessons) Refused(ctx context.Context, tenant, fingerprint string) (bool, error) {
	if b.refused {
		return false, errDown
	}
	return b.Lessons.Refused(ctx, tenant, fingerprint)
}

func (b brokenLessons) Refuse(ctx context.Context, tenant string, r learning.Refusal) error {
	if b.refuse {
		return errDown
	}
	return b.Lessons.Refuse(ctx, tenant, r)
}

func failing(t *testing.T, w *world, ids ...string) error {
	t.Helper()
	_, err := w.deps.Apply(context.Background(), apply.Request{Tenant: tenant, Run: momoRun, Lessons: ids})
	return err
}

// TestEveryStorageFailureIsReturned fails each store apply reaches and expects the failure back.
func TestEveryStorageFailureIsReturned(t *testing.T) {
	cases := map[string]func(w *world){
		"read":    func(w *world) { w.deps.Lessons = brokenLessons{Lessons: w.lessons, read: true} },
		"move":    func(w *world) { w.deps.Lessons = brokenLessons{Lessons: w.lessons, move: true} },
		"refused": func(w *world) { w.deps.Lessons = brokenLessons{Lessons: w.lessons, refused: true} },
		"refuse":  func(w *world) { w.deps.Lessons = brokenLessons{Lessons: w.lessons, refuse: true} },
		"guard":   func(w *world) { w.deps.Guard = apply.LimitCheck{Live: live{err: errDown}} },
		"events":  func(w *world) { w.events.err = errDown },
		"rewrite": func(w *world) { w.deps.Rewriter.Events = w.events; w.events.err = errDown },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.propose(t, knowledge(1, learning.StateApproved))
			w.propose(t, knowledge(2, learning.StateRefused))
			w.propose(t, agentLesson(3, learning.KindSetup, "budget:0.5"))
			breakIt(w)
			if err := failing(t, w, lessonID(1), lessonID(2), lessonID(3)); err == nil {
				t.Error("a storage failure was swallowed")
			}
		})
	}
}

// TestATicketThatCannotBeSentWaitsForARetry fails the find, the cases and the create of a ticket.
func TestATicketThatCannotBeSentWaitsForARetry(t *testing.T) {
	cases := map[string]func(w *world){
		"find":   func(w *world) { w.tickets.lost = errDown },
		"cases":  func(w *world) { w.deps.Replay.Cases = brokenCases{} },
		"create": func(w *world) { w.tickets.err = errDown },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.propose(t, agentLesson(1, learning.KindPrompt, "prompt"))
			breakIt(w)
			result := w.apply(t, apply.Request{Lessons: []string{lessonID(1)}})
			if len(result.Failed) != 1 || w.state(t, lessonID(1)) != learning.StateApproved {
				t.Errorf("the result is %+v", result)
			}
		})
	}
}

type brokenCases struct{}

func (brokenCases) Keep(context.Context, string, learning.Case) error { return errDown }

func (brokenCases) Cases(context.Context, string, string, string, int) ([]learning.Case, error) {
	return nil, errDown
}
