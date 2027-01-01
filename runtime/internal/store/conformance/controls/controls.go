// Package controls is the shared conformance suite of the control state and its record of controls. The memory,
// embedded and Postgres stores each run it, so every guard process on one store obeys one state (B7).
package controls

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the store under test. Second opens another handle on the same store, as a second guard would; nil
// uses the store itself. StepDown takes the store back one schema version; nil for a store with no schema, whose
// step down check is then not run.
type Harness struct {
	Fresh    func(t *testing.T) store.Store
	Second   func(t *testing.T, s store.Store) store.Store
	StepDown func(ctx context.Context, s store.Store) error
}

// Run runs every check of the controls.
func Run(t *testing.T, h Harness) {
	t.Helper()
	On(suite.Of(t), h)
}

// On runs every check of the controls on a real test or a recorder.
func On(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-26 a control set on one handle is read at once on another", func(t suite.T) { shared(t, h) })
	t.Run("AC-27 AC-22 a write from a stale revision is refused and writes nothing", func(t suite.T) { stale(t, h) })
	t.Run("AC-27 records are appended and listed newest first", func(t suite.T) { appended(t, h) })
	t.Run("AC-1 a record keeps the runs it named, none of them and its count", func(t suite.T) { named(t, h) })
	t.Run("AC-30 a held run's approval times move on by the time held", func(t suite.T) { shifted(t, h) })
	t.Run("AC-8 a stopped run's approval closes whatever its deadline", func(t suite.T) { closed(t, h) })
	if h.StepDown != nil {
		t.Run("AC-27 AC-43 the step down is refused while a control is in force", func(t suite.T) { down(t, h) })
	}
}

// pair opens a store and a second handle on it, or the same store twice when the harness has no second.
func pair(t suite.T, h Harness) (one, two store.Store) {
	t.Helper()
	one = h.Fresh(t.Testing())
	two = one
	if h.Second != nil {
		two = h.Second(t.Testing(), one)
	}
	return one, two
}

// operator is who applies every control in the suite.
const operator = "ops"

func noon() time.Time {
	return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
}

func pause(revision int64) (store.ControlState, store.ControlRecord) {
	return store.ControlState{Action: store.ControlPause, Revision: revision, Who: operator, At: noon(), Reason: "deploy"},
		store.ControlRecord{
			Action: store.ControlPause, Outcome: store.ControlApplied, Who: operator, At: noon(), Before: store.ControlNone,
		}
}

func shared(t suite.T, h Harness) {
	t.Helper()
	one, two := pair(t, h)
	held, err := two.Control()
	if err != nil || held.Action != store.ControlNone || held.Revision != 0 {
		t.Fatalf("a fresh store holds %+v (%v), want none at revision zero", held, err)
	}
	if _, err := one.SetControl(pause(1)); err != nil {
		t.Fatalf("setting pause: %v", err)
	}
	held, err = two.Control()
	if err != nil || held.Action != store.ControlPause || held.Who != operator || !held.At.Equal(noon()) {
		t.Fatalf("the other handle reads %+v (%v), want pause by the operator", held, err)
	}
}

func stale(t suite.T, h Harness) {
	t.Helper()
	one, two := pair(t, h)
	if _, err := one.SetControl(pause(1)); err != nil {
		t.Fatalf("the first write: %v", err)
	}
	stop, record := pause(1)
	stop.Action = store.ControlStop
	held, err := two.SetControl(stop, record)
	if !errors.Is(err, store.ErrStaleControl) || held.Action != store.ControlPause {
		t.Fatalf("the stale write gave %+v %v, want the pause in force and ErrStaleControl", held, err)
	}
	records, err := one.ControlRecords(10)
	if err != nil || len(records) != 1 {
		t.Fatalf("the stale write left %d records (%v), want 1", len(records), err)
	}
}

func appended(t suite.T, h Harness) {
	t.Helper()
	s, _ := pair(t, h)
	for i, outcome := range []string{store.ControlRefused, store.ControlApplied, store.ControlRefused} {
		record := store.ControlRecord{Action: store.ControlStop, Outcome: outcome, Who: operator, At: noon(), Runs: i}
		if err := s.RecordControl(record); err != nil {
			t.Fatalf("appending a record: %v", err)
		}
	}
	records, err := s.ControlRecords(2)
	if err != nil || len(records) != 2 || records[0].Runs != 2 || records[1].Runs != 1 {
		t.Fatalf("the newest two records are %+v (%v)", records, err)
	}
	if records[0].Seq <= records[1].Seq || records[0].Who != operator || !records[0].At.Equal(noon()) {
		t.Fatalf("the records are not newest first with who and when: %+v", records)
	}
}

// named checks a release that named runs and reached none, and one of every held run, through a second handle.
func named(t suite.T, h Harness) {
	t.Helper()
	one, two := pair(t, h)
	record := store.ControlRecord{
		Action: store.ControlRelease, Outcome: store.ControlApplied, Who: operator, At: noon(), Before: store.ControlNone,
	}
	ids := []string{"run_held", "run_waiting"}
	record.Named = slices.Clone(ids)
	if err := one.RecordControl(record); err != nil {
		t.Fatalf("appending a release that names runs: %v", err)
	}
	record.Named[0] = "run_other"
	record.Named, record.Runs = nil, 2
	if err := one.RecordControl(record); err != nil {
		t.Fatalf("appending a release of every held run: %v", err)
	}
	records, err := two.ControlRecords(2)
	if err != nil || len(records) != 2 {
		t.Fatalf("the two releases are %+v (%v)", records, err)
	}
	if got := records[1]; !slices.Equal(got.Named, ids) || got.Runs != 0 {
		t.Errorf("the release that named two runs reads as %+v", got)
	}
	if got := records[0]; len(got.Named) != 0 || got.Runs != 2 {
		t.Errorf("the release of every held run reads as %+v", got)
	}
}

func down(t suite.T, h Harness) {
	t.Helper()
	s, _ := pair(t, h)
	if _, err := s.SetControl(pause(1)); err != nil {
		t.Fatalf("setting pause: %v", err)
	}
	if err := h.StepDown(context.Background(), s); err == nil {
		t.Fatalf("the step down under pause was not refused")
	}
	if held, err := s.Control(); err != nil || held.Action != store.ControlPause {
		t.Fatalf("the refused step down left %+v (%v)", held, err)
	}
}

func shifted(t suite.T, h Harness) {
	s := h.Fresh(t.Testing())
	at := noon()
	given := store.Approval{
		ID: "appr_held", RunID: "run_held", Path: "ask", Approvers: []string{"lead"}, Count: 1,
		Status: store.ApprovalPending, ExpiresAt: at, RemindAt: at.Add(-time.Hour),
	}
	if err := s.CreateApproval(given); err != nil {
		t.Fatalf("creating an approval: %v", err)
	}
	moved, err := s.ShiftApproval(given.ID, 2*time.Hour)
	if err != nil {
		t.Fatalf("shifting an approval: %v", err)
	}
	read, _ := s.Approval(given.ID)
	if !moved.ExpiresAt.Equal(at.Add(2*time.Hour)) || !read.RemindAt.Equal(at.Add(time.Hour)) ||
		!read.EscalateAt.IsZero() {
		t.Errorf("the shifted approval is %+v", read)
	}
}

func closed(t suite.T, h Harness) {
	s := h.Fresh(t.Testing())
	given := store.Approval{
		ID: "appr_open", RunID: "run_stopped", Path: "ask", Approvers: []string{"lead"}, Count: 1,
		Status: store.ApprovalPending, RemindAt: noon(),
	}
	if err := s.CreateApproval(given); err != nil {
		t.Fatalf("creating an approval: %v", err)
	}
	first, done, err := s.CloseApproval(given.ID)
	if err != nil || !done || first.Status != store.ApprovalExpired {
		t.Fatalf("closing an approval with no deadline gave %+v, %v (%v)", first, done, err)
	}
	if _, again, err := s.CloseApproval(given.ID); err != nil || again {
		t.Errorf("closing it again gave %v (%v)", again, err)
	}
	pending, err := s.PendingApprovals()
	if err != nil || len(pending) != 0 {
		t.Errorf("a closed approval is still pending: %v (%v)", pending, err)
	}
	if _, _, err := s.CloseApproval("appr_missing"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("closing a missing approval gave %v", err)
	}
}
