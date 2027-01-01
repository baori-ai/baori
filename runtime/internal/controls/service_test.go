package controls_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers/approverstest"
	"github.com/baori-ai/baori/runtime/internal/controls"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/seams"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const operator = "ops"

type fixed struct{}

func (fixed) Now() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }

type effects struct {
	settled, released, cancelled int
	fail                         error
}

func (e *effects) Enforce() error { e.settled++; return e.fail }

func (e *effects) Release(ids []string, _ string) (int, error) { e.released++; return len(ids), nil }

func (e *effects) Cancel(ids []string, _ string) (int, error) {
	e.cancelled++
	return len(ids) + 1, nil
}

func service(t *testing.T, s store.Controls) (*controls.Service, *effects) {
	t.Helper()
	made, err := controls.New(s, fixed{})
	if err != nil {
		t.Fatal(err)
	}
	e := &effects{}
	made.Effect(e)
	return made, e
}

func apply(t *testing.T, s *controls.Service, action string) error {
	t.Helper()
	_, err := s.Apply(controls.Request{Action: action, Who: operator, Revision: -1})
	return err
}

func TestFR5TheTableIsAByteCopyOfTheContract(t *testing.T) {
	contract, err := os.ReadFile("../../../packages/contract/schema/controls.json")
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile("controls.schema.json")
	if err != nil || !bytes.Equal(contract, copied) {
		t.Fatal("controls.schema.json differs from the contract, run go generate ./internal/controls")
	}
}

func TestINV1EveryCellOfTheB7TableHasItsOutcome(t *testing.T) {
	table, err := controls.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		store.ControlPause: {
			seams.OutcomeQueue, seams.OutcomeFinish, seams.OutcomeWait, seams.OutcomeSkip, seams.OutcomeKeep,
		},
		store.ControlStop: {
			seams.OutcomeRefuse, seams.OutcomeStop, seams.OutcomeCancel, seams.OutcomeOff, seams.OutcomeRefuse,
		},
		store.ControlEmergencyStop: {
			seams.OutcomeRefuseAtOnce, seams.OutcomeHold, seams.OutcomeHold, seams.OutcomeOff, seams.OutcomeHold,
		},
		store.ControlNone: {
			seams.OutcomeAsToday, seams.OutcomeAsToday, seams.OutcomeAsToday, seams.OutcomeAsToday, seams.OutcomeAsToday,
		},
	}
	columns := []string{
		seams.ColumnNewRuns, seams.ColumnRunningWork, seams.ColumnParkedRuns, seams.ColumnSchedules, seams.ColumnTickets,
	}
	for action, outcomes := range want {
		for i, column := range columns {
			got, err := table.Outcome(action, column)
			if err != nil || got != outcomes[i] {
				t.Errorf("%s under %s: got %s (%v), want %s", column, action, got, err, outcomes[i])
			}
		}
	}
	if _, err := (controls.Table{Rows: []controls.Row{{Action: "x"}}}).Outcome("x", "y"); err == nil {
		t.Error("a cell with no words gave no error")
	}
}

func after(t *testing.T, s store.Controls, before []string) *controls.Service {
	t.Helper()
	made, _ := service(t, s)
	for _, action := range before {
		if err := apply(t, made, action); err != nil {
			t.Fatal(err)
		}
	}
	return made
}

// AC-20 AC-21.
func TestAC20AC21OnlyTheAllowedMovesApplyAndEveryOtherIsRefusedAndRecorded(t *testing.T) {
	for _, c := range []struct {
		name    string
		before  []string
		action  string
		applied bool
	}{
		{"unpause with no control", nil, store.ControlUnpause, false},
		{"undo stop with no control", nil, store.ControlUndoStop, false},
		{"undo emergency stop with no control", nil, store.ControlUndoEmergencyStop, false},
		{"stop under emergency stop", []string{store.ControlEmergencyStop}, store.ControlStop, false},
		{"pause under emergency stop", []string{store.ControlEmergencyStop}, store.ControlPause, false},
		{"pause under stop", []string{store.ControlStop}, store.ControlPause, false},
		{"stop under pause", []string{store.ControlPause}, store.ControlStop, true},
		{"emergency stop under pause", []string{store.ControlPause}, store.ControlEmergencyStop, true},
		{"emergency stop under stop", []string{store.ControlStop}, store.ControlEmergencyStop, true},
		{"a second pause", []string{store.ControlPause}, store.ControlPause, false},
		{"unpause", []string{store.ControlPause}, store.ControlUnpause, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := memory.New()
			made := after(t, s, c.before)
			err := apply(t, made, c.action)
			var refused *controls.RefusedError
			if c.applied != (err == nil) || (!c.applied && !errors.As(err, &refused)) {
				t.Fatalf("got %v, want applied %v", err, c.applied)
			}
			records, _ := s.ControlRecords(10)
			if len(records) != len(c.before)+1 || records[0].Action != c.action {
				t.Fatalf("the records are %+v", records)
			}
			if !c.applied && (records[0].Outcome != store.ControlRefused || !strings.Contains(records[0].Why, "in force")) {
				t.Errorf("the refusal was recorded as %+v", records[0])
			}
		})
	}
}

// AC-22: of two operators who read the same state only one applies.
func TestAC22OfTwoOperatorsFromOneReadOnlyOneApplies(t *testing.T) {
	s := memory.New()
	made, _ := service(t, s)
	if _, err := made.Apply(controls.Request{Action: store.ControlPause, Who: "ann", Revision: 0}); err != nil {
		t.Fatal(err)
	}
	_, err := made.Apply(controls.Request{Action: store.ControlStop, Who: "bob", Revision: 0})
	if err == nil || !strings.Contains(err.Error(), "Pause is in force, applied by ann") {
		t.Fatalf("the stale press gave %v", err)
	}
	if held, _ := made.State(); held.Action != store.ControlPause {
		t.Errorf("the state is %+v", held)
	}
}

type staleOnWrite struct{ *memory.Store }

func (staleOnWrite) SetControl(store.ControlState, store.ControlRecord) (store.ControlState, error) {
	return store.ControlState{Action: store.ControlStop, Who: "bob"}, store.ErrStaleControl
}

type brokenWrite struct{ *memory.Store }

var errBroken = errors.New("broken")

func (brokenWrite) SetControl(store.ControlState, store.ControlRecord) (store.ControlState, error) {
	return store.ControlState{}, errBroken
}

type brokenRead struct{ *memory.Store }

func (brokenRead) Control() (store.ControlState, error) { return store.ControlState{}, errBroken }

func (brokenRead) RecordControl(store.ControlRecord) error { return errBroken }

// AC-28: a control the store did not take is not in force and affects no run.
func TestAC28AControlTheStoreDidNotTakeIsNotInForceAndAffectsNoRun(t *testing.T) {
	made, e := service(t, brokenWrite{memory.New()})
	if err := apply(t, made, store.ControlStop); !errors.Is(err, controls.ErrNotInForce) {
		t.Fatalf("a failed write gave %v", err)
	}
	if held, _ := made.State(); held.Action != store.ControlNone || e.settled != 0 {
		t.Errorf("the failed stop left %+v and settled %d times", held, e.settled)
	}
	race, _ := service(t, staleOnWrite{memory.New()})
	if err := apply(t, race, store.ControlPause); err == nil || !strings.Contains(err.Error(), "Stop is in force") {
		t.Errorf("a write that lost the race gave %v", err)
	}
	unread, _ := service(t, brokenRead{memory.New()})
	for _, action := range []string{store.ControlPause, store.ControlRelease} {
		if err := apply(t, unread, action); !errors.Is(err, controls.ErrNotInForce) {
			t.Errorf("%s on an unread state gave %v", action, err)
		}
	}
	if err := unread.Refuse(controls.Request{Action: store.ControlStop}, "no"); !errors.Is(err, controls.ErrNotInForce) {
		t.Errorf("a refusal on an unread state gave %v", err)
	}
	if _, err := unread.Verdict(seams.ColumnNewRuns); err == nil {
		t.Error("a verdict on an unread state gave no error")
	}
}

// AC-35: a reason is plain text of at most 500 characters and may be left out.
func TestAC35AReasonIsPlainTextOfAtMost500CharactersAndMayBeLeftOut(t *testing.T) {
	long := "<b>bad</b>\x00\n\t" + strings.Repeat("é", 600)
	cleaned := controls.Clean(long)
	if strings.ContainsAny(cleaned, "\x00\n\t") || len([]rune(cleaned)) != controls.ReasonLimit {
		t.Fatalf("the reason kept %q", cleaned[:20])
	}
	if !strings.HasPrefix(cleaned, "<b>bad</b>") {
		t.Errorf("markup is kept as text, not dropped: %q", cleaned[:20])
	}
	made, _ := service(t, memory.New())
	if err := apply(t, made, store.ControlPause); err != nil {
		t.Errorf("a control with no reason gave %v", err)
	}
}

func TestFR36AReleaseWaitsForTheUndoAndACancelComesAtAnyTime(t *testing.T) {
	s := memory.New()
	made, e := service(t, s)
	if err := apply(t, made, store.ControlEmergencyStop); err != nil || e.settled != 1 {
		t.Fatalf("the emergency stop gave %v and settled %d times", err, e.settled)
	}
	if apply(t, made, store.ControlRelease) == nil {
		t.Error("a release under emergency stop was not refused")
	}
	_, err := made.Apply(controls.Request{Action: store.ControlCancel, Who: operator, Runs: []string{"run_1"}})
	if err != nil || e.cancelled != 1 {
		t.Fatalf("the cancel gave %v", err)
	}
	undone := apply(t, made, store.ControlUndoEmergencyStop)
	if err := errors.Join(undone, apply(t, made, store.ControlRelease)); err != nil || e.released != 1 {
		t.Fatalf("the undo and release gave %v", err)
	}
	records, _ := s.ControlRecords(1)
	if records[0].Action != store.ControlRelease || records[0].Outcome != store.ControlApplied {
		t.Errorf("the release was recorded as %+v", records[0])
	}
}

// AC-28: a settle that fails and a service with no engine are told the control did not take.
func TestAC28ASettleThatFailsAndAServiceWithNoEngineAreTold(t *testing.T) {
	made, e := service(t, memory.New())
	e.fail = errBroken
	if err := apply(t, made, store.ControlPause); !errors.Is(err, errBroken) || !errors.Is(err, controls.ErrUnsettled) {
		t.Errorf("a settle that failed gave %v", err)
	}
	bare, err := controls.New(memory.New(), fixed{})
	if err != nil || apply(t, bare, store.ControlPause) != nil || apply(t, bare, store.ControlCancel) == nil {
		t.Errorf("a service with no engine applies a control and refuses a cancel")
	}
}

func TestFR12AVerdictCarriesTheFixedSentenceOfItsRefusal(t *testing.T) {
	made, _ := service(t, memory.New())
	for _, c := range []struct{ action, outcome, sentence string }{
		{store.ControlPause, seams.OutcomeQueue, "Queued for later"},
		{store.ControlStop, seams.OutcomeRefuse, "Stop is in force on this guard, so this is refused; try again " +
			"after Undo stop."},
		{store.ControlEmergencyStop, seams.OutcomeRefuseAtOnce, "Emergency stop is in force on this guard, so this " +
			"is refused; try again after Undo emergency stop."},
	} {
		if err := apply(t, made, c.action); err != nil {
			t.Fatal(err)
		}
		verdict, err := made.Verdict(seams.ColumnNewRuns)
		if err != nil || verdict.Outcome != c.outcome || verdict.Sentence != c.sentence || verdict.Who != operator {
			t.Errorf("under %s the verdict is %+v (%v)", c.action, verdict, err)
		}
	}
	if made.Table().Name(store.ControlNone) != "no control" || made.Table().Name(store.ControlUnpause) != "Unpause" {
		t.Error("the names of no control and an undo are wrong")
	}
}

type unrecorded struct{ *memory.Store }

func (unrecorded) RecordControl(store.ControlRecord) error { return errBroken }

// AC-18: a refused attempt is recorded, or the failure to record it is told.
func TestAC18ARefusedAttemptIsRecordedOrItsFailureIsTold(t *testing.T) {
	s := memory.New()
	made, _ := service(t, s)
	var refused *controls.RefusedError
	if err := made.Refuse(controls.Request{Action: store.ControlStop, Who: "key"}, "no"); !errors.As(err, &refused) {
		t.Fatalf("the refusal gave %v", err)
	}
	if records, _ := s.ControlRecords(1); len(records) != 1 || records[0].Why != "no" {
		t.Errorf("the refusal was recorded as %+v", records)
	}
	lost, _ := service(t, unrecorded{memory.New()})
	if err := lost.Refuse(controls.Request{Action: store.ControlStop}, "no"); errors.As(err, &refused) || err == nil {
		t.Errorf("a refusal that could not be recorded gave %v", err)
	}
}

// waitingRuns gives a service whose engine is the real one, with runs that wait for a person, held by an emergency stop
// that is undone again, and a last run started after it, which waits and was never held.
func waitingRuns(t *testing.T, held int) (*controls.Service, store.Controls, []string, string) {
	t.Helper()
	runs := memory.New()
	made, err := controls.New(runs, fixed{})
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(engine.Options{
		Store: runs, Worker: workertest.New(), Hub: events.NewHub(), Logger: slog.New(slog.DiscardHandler),
		Approvers: approverstest.Shop(), Controls: made,
	})
	t.Cleanup(e.Close)
	made.Effect(e.Effects())
	asks, err := plan.Decode(strings.NewReader(`{"plan":1,"agent":"demo","version":"1.0.0","input":{},"steps":[` +
		`{"id":"ask","kind":"approval","approvers":["lead"],"via":{"email":true}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	begin := func() string {
		id, err := e.Start(engine.StartRequest{Plan: asks})
		if err != nil {
			t.Fatal(err)
		}
		e.Wait()
		return id
	}
	ids := []string{}
	for range held {
		ids = append(ids, begin())
	}
	for _, action := range []string{store.ControlEmergencyStop, store.ControlUndoEmergencyStop} {
		if err := apply(t, made, action); err != nil {
			t.Fatal(err)
		}
	}
	return made, runs, ids, begin()
}

// recorded applies a control that names runs and gives the record of it. The answer to the person must be a success.
func recorded(
	t *testing.T, s *controls.Service, kept store.Controls, action string, ids ...string,
) store.ControlRecord {
	t.Helper()
	if _, err := s.Apply(controls.Request{Action: action, Who: operator, Revision: -1, Runs: ids}); err != nil {
		t.Fatalf("%s gave the person %v, want a success", action, err)
	}
	records, err := kept.ControlRecords(1)
	if err != nil || len(records) != 1 {
		t.Fatalf("the last record is %+v (%v)", records, err)
	}
	got := records[0]
	if got.Action != action || got.Outcome != store.ControlApplied || got.Who != operator || got.At.IsZero() {
		t.Errorf("the record of %s is %+v", action, got)
	}
	return got
}

// AC-1 AC-2: a second release or cancel of the same run is a success for the person, and its record says 0 runs.
func TestAC1AC2ASecondReleaseOrCancelRecordsNoRun(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			s, kept, held, _ := waitingRuns(t, 1)
			if got := recorded(t, s, kept, action, held...); got.Runs != 1 {
				t.Errorf("the first %s recorded %d runs, want 1", action, got.Runs)
			}
			if got := recorded(t, s, kept, action, held...); got.Runs != 0 {
				t.Errorf("the second %s recorded %d runs, want 0", action, got.Runs)
			}
		})
	}
}

// AC-3: of a held run, a run that is not held, and the held run named again, one run is recorded.
func TestAC3AListCountsTheHeldRunOnceAndNotTheOther(t *testing.T) {
	for _, action := range []string{store.ControlRelease, store.ControlCancel} {
		t.Run(action, func(t *testing.T) {
			s, kept, held, other := waitingRuns(t, 1)
			if got := recorded(t, s, kept, action, held[0], other, held[0]); got.Runs != 1 {
				t.Errorf("%s recorded %d runs, want 1", action, got.Runs)
			}
		})
	}
}
