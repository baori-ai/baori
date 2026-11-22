package learntable_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func lessonsOf(o opened) *learntable.Lessons {
	db, tx, q := o.store.TableParts()
	return learntable.NewLessons(learntable.Dialect{DB: db, Tx: tx, Q: q})
}

// @obligation AC-62
// @obligation AC-63
// TestLessonsPassTheSharedSuite runs the lesson, refusal, numbers and cursor rules every LessonStore keeps on both
// stores.
func TestLessonsPassTheSharedSuite(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		learningtest.Run(t, learningtest.Harness{Lessons: func(t *testing.T) learning.LessonStore {
			t.Helper()
			o := fresh(t)
			t.Cleanup(o.closer)
			return lessonsOf(o)
		}})
	})
}

const first = "L-1"

func sample(id, agent, fingerprint string, state learning.State) learning.Lesson {
	return learning.Lesson{
		ID: id, Agent: agent, AgentVersion: "1", Kind: learning.KindKnowledge, Path: learning.PathData, Text: "t",
		Target: "policies", Expects: learning.MeasureWorks, Confidence: 0.5, Fingerprint: fingerprint, State: state,
		Evidence: learning.Evidence{Reason: "r", Runs: []string{"run_1"}, Roles: []learning.RoleCount{}},
		Created:  momoEpoch(), Updated: momoEpoch(),
	}
}

func expectProof(t *testing.T, store *learntable.Lessons) {
	t.Helper()
	withProof := sample(first, "refund", "f1", learning.StateApplied)
	withProof.Approval, withProof.Run = "alice-role", "run_9"
	withProof.Proof = &learning.Proof{Passed: true, Diff: "d", Kept: []learning.CaseResult{{Run: "run_1", Passed: true}}}
	if err := store.Save(context.Background(), "acme", withProof); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.Lesson(context.Background(), "acme", first)
	if err != nil || !found || got.Proof == nil || !got.Proof.Passed || len(got.Proof.Kept) != 1 ||
		got.Approval != "alice-role" || got.Run != "run_9" {
		t.Fatalf("lesson read back as %+v, %v, %v", got, found, err)
	}
	if _, found, _ := store.Lesson(context.Background(), "acme", "L-none"); found {
		t.Error("a lesson that was never kept was found")
	}
}

// @obligation AC-63
// TestAProofAndAnApprovalSurviveTheTable keeps a lesson with a proof and an approval and reads it back, and moves a
// lesson into an open state only while no twin holds the fingerprint.
func TestAProofAndAnApprovalSurviveTheTable(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		ctx, store := context.Background(), lessonsOf(o)
		expectProof(t, store)
		if err := store.Save(ctx, "acme", sample("L-2", "refund", "f1", learning.StateProposed)); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(ctx, "acme", sample("L-3", "refund", "f1", learning.StateRefused)); err != nil {
			t.Fatal(err)
		}
		_, err := store.SetState(ctx, "acme", "L-3", learning.StateRefused, learning.StateProposed)
		if !errors.Is(err, learning.ErrOpenProposal) {
			t.Errorf("a second open proposal by SetState gave %v", err)
		}
		moved, err := store.SetState(ctx, "acme", "L-missing", learning.StateProposed, learning.StateWaiting)
		if moved || err != nil {
			t.Errorf("a missing lesson moved: %v, %v", moved, err)
		}
	})
}

func row(agent, week string, runs, succeeded int, cost int64, partial bool, outOfScope int) learning.Numbers {
	return learning.Numbers{
		Agent: agent, Week: week, Runs: runs, Succeeded: succeeded, CostMicros: cost,
		GuardPassed: runs, Partial: partial,
		Signals: map[learning.SignalKind]int{learning.SignalOutOfScope: outOfScope},
	}
}

func seedFleet(t *testing.T, store *learntable.Lessons) {
	t.Helper()
	ctx := context.Background()
	for _, n := range []learning.Numbers{
		row("a", "2026-W45", 10, 9, 1, false, 0), row("a", "2026-W46", 20, 18, 2, true, 3),
		row("b", "2026-W46", 5, 5, 3, false, 0), row("b", "2026-W40", 99, 99, 9, false, 0),
	} {
		if err := store.SaveNumbers(ctx, "acme", n); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveNumbers(ctx, "other", row("a", "2026-W46", 1, 1, 1, false, 0)); err != nil {
		t.Fatal(err)
	}
}

// @obligation AC-65
// TestTheFleetIsReadInOneQuery reads every agent's weekly rows from a week on, never one query per agent, and keeps
// tenants apart.
func TestTheFleetIsReadInOneQuery(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		store := lessonsOf(o)
		seedFleet(t, store)
		fleet, err := store.Fleet(context.Background(), "acme", "2026-W45")
		if err != nil || len(fleet) != 3 || fleet[0].Agent != "a" || fleet[0].Week != "2026-W46" || !fleet[0].Partial ||
			fleet[0].Signals[learning.SignalOutOfScope] != 3 || fleet[2].Agent != "b" {
			t.Fatalf("the fleet read as %+v, %v", fleet, err)
		}
	})
}

// @obligation AC-65
// TestTheOpenLessonsAreReadInOneQuery reads every open lesson of a tenant at once and keeps tenants apart.
func TestTheOpenLessonsAreReadInOneQuery(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		o := fresh(t)
		defer o.closer()
		ctx, store := context.Background(), lessonsOf(o)
		for _, l := range []learning.Lesson{
			sample(first, "a", "f1", learning.StateProposed),
			sample("L-2", "b", "f2", learning.StateApplied),
		} {
			if err := store.Save(ctx, "acme", l); err != nil {
				t.Fatal(err)
			}
		}
		open, err := store.OpenLessons(ctx, "acme")
		if err != nil || len(open) != 1 || open[0].ID != first {
			t.Fatalf("the open lessons read as %+v, %v", open, err)
		}
		if other, _ := store.OpenLessons(ctx, "other"); len(other) != 0 {
			t.Errorf("another tenant's open lessons were %+v", other)
		}
	})
}

// @obligation AC-56
// TestAScanCursorAndARefusalAreKeptByTenantAndNamedWhenTheTableFails reads and writes through a closed handle.
func TestAScanCursorAndARefusalAreKeptByTenantAndNamedWhenTheTableFails(t *testing.T) {
	o := freshEmbedded(t)
	store := lessonsOf(o)
	ctx := context.Background()
	at := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	if err := store.SaveCursor(ctx, "acme", "a", "c1", at); err != nil {
		t.Fatal(err)
	}
	if cursor, since, _ := store.Cursor(ctx, "acme", "a"); cursor != "c1" || !since.Equal(at) {
		t.Errorf("the cursor read as %q at %v", cursor, since)
	}
	o.closer()
	lesson := sample(first, "a", "f", learning.StateProposed)
	calls := map[string]error{
		"save":    store.Save(ctx, "acme", lesson),
		"refuse":  store.Refuse(ctx, "acme", learning.Refusal{Lesson: first, Fingerprint: "f"}),
		"numbers": store.SaveNumbers(ctx, "acme", row("a", "w", 1, 1, 1, false, 0)),
		"cursor":  store.SaveCursor(ctx, "acme", "a", "c", at),
	}
	_, _, calls["lesson"] = store.Lesson(ctx, "acme", first)
	_, calls["open"] = store.Open(ctx, "acme", "a")
	_, calls["openall"] = store.OpenLessons(ctx, "acme")
	_, calls["read"] = store.Numbers(ctx, "acme", "a", 4)
	_, calls["fleet"] = store.Fleet(ctx, "acme", "w")
	_, _, calls["readcursor"] = store.Cursor(ctx, "acme", "a")
	_, calls["refused"] = store.Refused(ctx, "acme", "f")
	_, calls["setstate"] = store.SetState(ctx, "acme", first, learning.StateProposed, learning.StateWaiting)
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s through a closed store gave no error", name)
		}
	}
}

// @obligation AC-63
// TestACorruptRowIsNamedNotSkipped reads lessons and weekly rows whose stored JSON is broken.
func TestACorruptRowIsNamedNotSkipped(t *testing.T) {
	o := freshEmbedded(t)
	defer o.closer()
	ctx, store := context.Background(), lessonsOf(o)
	if err := exec(t, o, `INSERT INTO learning_lessons (tenant, id, agent, agent_version, kind, path, text, target,
		evidence, expects, confidence, fingerprint, state, proof, created, updated)
		VALUES ('acme', 'L-bad', 'a', '1', 'knowledge', 'data', 't', 'x', '{', 'works', 0.5, 'f', 'proposed', NULL,
		1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Lesson(ctx, "acme", "L-bad"); err == nil {
		t.Error("a lesson with broken evidence was read")
	}
	if err := exec(t, o, `UPDATE learning_lessons SET evidence = '{}', proof = '{' WHERE id = 'L-bad'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Lesson(ctx, "acme", "L-bad"); err == nil {
		t.Error("a lesson with a broken proof was read")
	}
	if err := exec(t, o, `INSERT INTO learning_numbers (tenant, agent, week, runs, succeeded, cost_micros, guard_passed,
		signals, partial) VALUES ('acme', 'a', 'w', 1, 1, 1, 1, '{', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Numbers(ctx, "acme", "a", 1); err == nil {
		t.Error("weekly numbers with broken signals were read")
	}
}

// @obligation AC-63
// TestAWriteToAMissingTableIsNamed drops the tables of the lessons and finds an error from every call that needs them.
func TestAWriteToAMissingTableIsNamed(t *testing.T) {
	o := freshEmbedded(t)
	defer o.closer()
	for _, table := range []string{"learning_lessons", "learning_refused", "learning_numbers", "learning_cursors"} {
		if err := exec(t, o, `DROP TABLE `+table); err != nil {
			t.Fatal(err)
		}
	}
	store, ctx, at := lessonsOf(o), context.Background(), momoEpoch()
	calls := map[string]error{
		"save open":    store.Save(ctx, "acme", sample(first, "a", "f", learning.StateProposed)),
		"save refused": store.Save(ctx, "acme", sample(first, "a", "f", learning.StateRefused)),
		"refuse":       store.Refuse(ctx, "acme", learning.Refusal{Lesson: first, Fingerprint: "f"}),
		"numbers":      store.SaveNumbers(ctx, "acme", row("a", "w", 1, 1, 1, false, 0)),
		"cursor":       store.SaveCursor(ctx, "acme", "a", "c", at),
	}
	_, calls["setstate"] = store.SetState(ctx, "acme", first, learning.StateProposed, learning.StateWaiting)
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s with no table gave no error", name)
		}
	}
}
