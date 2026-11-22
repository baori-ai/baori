package learntable_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/learningtest"
	"github.com/baori-ai/baori/runtime/internal/store/sqlstore/learntable"
)

func stoppedClock() time.Time { return momoEpoch() }

// TestCasesPassTheSharedSuite runs the case rules every CaseStore keeps on both stores, with a clock that never
// moves, so a case kept again is still the newest.
func TestCasesPassTheSharedSuite(t *testing.T) {
	bothStores(t, func(t *testing.T, fresh func(t *testing.T) opened) {
		t.Helper()
		learningtest.Run(t, learningtest.Harness{Cases: func(t *testing.T) learning.CaseStore {
			t.Helper()
			o := fresh(t)
			t.Cleanup(o.closer)
			return learntable.Cases{D: dialectOf(o), Now: stoppedClock}
		}})
	})
}

// TestACaseWithNoAnswersKeepsNullAndFailuresAreNamed keeps a case with empty parts and reads through broken handles.
func TestACaseWithNoAnswersKeepsNullAndFailuresAreNamed(t *testing.T) {
	o := freshEmbedded(t)
	defer o.closer()
	ctx, cases := context.Background(), learntable.Cases{D: dialectOf(o), Now: stoppedClock}
	if err := cases.Keep(ctx, "t", learning.Case{Agent: "a", Run: "r", Sort: learning.SortExposing}); err != nil {
		t.Fatal(err)
	}
	got, err := cases.Cases(ctx, "t", "a", learning.SortExposing, 5)
	if err != nil || len(got) != 1 || string(got[0].Answers) != "null" {
		t.Fatalf("got %+v %v", got, err)
	}
	if none, _ := cases.Cases(ctx, "t", "a", learning.SortExposing, -1); len(none) != 0 {
		t.Errorf("a negative limit gave %d cases", len(none))
	}
	broken := dialectOf(o)
	broken.Tx = func(context.Context, bool, func(*sql.Tx) error) error { return errors.New("down") }
	if err := (learntable.Cases{D: broken, Now: stoppedClock}).Keep(ctx, "t", learning.Case{}); err == nil {
		t.Error("a failed transaction kept a case")
	}
	if _, err := o.db.ExecContext(ctx, `ALTER TABLE learning_cases RENAME TO learning_cases_gone`); err != nil {
		t.Fatal(err)
	}
	if err := cases.Keep(ctx, "t", learning.Case{Agent: "a", Run: "r", Sort: learning.SortKept}); err == nil {
		t.Error("a case was kept with no table")
	}
	_ = o.db.Close()
	if _, err := cases.Cases(ctx, "t", "a", learning.SortKept, 1); err == nil {
		t.Error("a closed store gave cases")
	}
}

// TestKeepRefusesACaseWithNoSort holds the sort check of learning_cases.
func TestKeepRefusesACaseWithNoSort(t *testing.T) {
	o := freshEmbedded(t)
	defer o.closer()
	err := learntable.Cases{D: dialectOf(o), Now: stoppedClock}.Keep(context.Background(), "t",
		learning.Case{Agent: "a", Run: "r", Sort: "other", Input: json.RawMessage(`{}`)})
	if err == nil {
		t.Error("a case of an unknown sort was kept")
	}
}
