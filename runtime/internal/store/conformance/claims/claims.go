// Package claims is the shared conformance suite of the store's claims: leases and ticket answers. The memory,
// embedded and Postgres stores each run it, so the engine sees one rule whatever keeps its runs (AC-121).
package claims

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// Harness makes the store under test. Second opens another handle on the same store, as a second guard would; nil
// uses the store itself.
type Harness struct {
	Fresh  func(t *testing.T) store.Store
	Second func(t *testing.T, s store.Store) store.Store
}

// Run runs every check of the claims.
func Run(t *testing.T, h Harness) {
	t.Helper()
	On(suite.Of(t), h)
}

// On runs every check of the claims on a real test or a recorder.
func On(t suite.T, h Harness) {
	t.Helper()
	t.Run("AC-121 two holders never both take a live lease", func(t suite.T) { liveLease(t, h) })
	t.Run("AC-121 a lapsed lease is taken over and a renewal by a non-holder is refused", func(t suite.T) {
		lapsedLease(t, h)
	})
	t.Run("AC-121 a second ticket answer keeps the first", func(t suite.T) { firstAnswer(t, h) })
	t.Run("FR-27 FR-28 lapsed runs and undelivered answers are listed by lease and delivery", func(t suite.T) {
		resumePages(t, h)
		answeredPages(t, h)
	})
	t.Run("AC-24 a step holds at most its cap of distinct early answers and a repeat is not counted", func(t suite.T) {
		heldCap(t, h)
	})
	t.Run("AC-27 a held answer is marked delivered in the write that saves the step that took it", func(t suite.T) {
		heldTaken(t, h)
	})
	t.Run("AC-23 the held answers of an ended run are deleted in fixed batches", func(t suite.T) {
		heldForgotten(t, h)
	})
}

func pair(t suite.T, h Harness) (store.Store, store.Store) {
	t.Helper()
	one := h.Fresh(t.Testing())
	if h.Second == nil {
		return one, one
	}
	return one, h.Second(t.Testing(), one)
}

func take(t suite.T, s store.Store, holder string, until, now time.Time) (store.Lease, bool) {
	t.Helper()
	held, taken, err := s.TakeLease(store.Lease{Scope: store.LeaseRun, Key: runOne, Holder: holder, Until: until}, now)
	if err != nil {
		t.Fatalf("taking a lease: %v", err)
	}
	return held, taken
}

func liveLease(t suite.T, h Harness) {
	one, two := pair(t, h)
	if _, taken := take(t, one, "a", start().Add(30*time.Second), start()); !taken {
		t.Fatal("a free lease was not taken")
	}
	held, taken := take(t, two, "b", start().Add(40*time.Second), start().Add(10*time.Second))
	if taken || held.Holder != "a" || !held.Until.Equal(start().Add(30*time.Second)) {
		t.Fatalf("a live lease was taken by another holder: %+v %v", held, taken)
	}
	if _, renewed := take(t, one, "a", start().Add(50*time.Second), start().Add(20*time.Second)); !renewed {
		t.Error("the holder could not renew its own lease")
	}
	live, found, err := two.HeldLease(store.LeaseRun, runOne, start().Add(45*time.Second))
	if err != nil || !found || live.Holder != "a" {
		t.Errorf("the renewed lease is not held: %+v %v %v", live, found, err)
	}
	if _, found, _ := two.HeldLease(store.LeaseRun, "other", start()); found {
		t.Error("a lease nobody took is held")
	}
}

func lapsedLease(t suite.T, h Harness) {
	one, two := pair(t, h)
	take(t, one, "a", start().Add(30*time.Second), start())
	if _, found, _ := two.HeldLease(store.LeaseRun, runOne, start().Add(30*time.Second)); found {
		t.Error("a lapsed lease is still held")
	}
	if _, taken := take(t, two, "b", start().Add(60*time.Second), start().Add(31*time.Second)); !taken {
		t.Fatal("a lapsed lease was not taken over")
	}
	held, renewed := take(t, one, "a", start().Add(70*time.Second), start().Add(32*time.Second))
	if renewed || held.Holder != "b" {
		t.Errorf("the old holder renewed a lease another took over: %+v", held)
	}
	if freed, err := one.FreeLease(store.LeaseRun, runOne, "a"); err != nil || freed {
		t.Errorf("a non-holder freed the lease: %v %v", freed, err)
	}
	if freed, err := two.FreeLease(store.LeaseRun, runOne, "b"); err != nil || !freed {
		t.Errorf("the holder could not free its lease: %v %v", freed, err)
	}
	if _, taken := take(t, one, "a", start().Add(90*time.Second), start().Add(33*time.Second)); !taken {
		t.Error("a freed lease was not free")
	}
}

func firstAnswer(t suite.T, h Harness) {
	one, two := pair(t, h)
	payload := map[string]any{"ok": true}
	first := store.TicketAnswer{RunID: runOne, Path: verifyPath, Attempt: 1, Payload: payload, At: start()}
	if kept, saved, err := one.SaveTicketAnswer(first); err != nil || !saved || kept.Path != verifyPath {
		t.Fatalf("the first answer was not saved: %+v %v %v", kept, saved, err)
	}
	second := first
	second.Payload = map[string]any{"ok": false}
	second.At = start().Add(time.Second)
	kept, saved, err := two.SaveTicketAnswer(second)
	if first, _ := kept.Payload.(map[string]any); err != nil || saved || first["ok"] != true || !kept.At.Equal(start()) {
		t.Errorf("a second answer replaced the first: %+v %v %v", kept, saved, err)
	}
	listedAnswers(t, one, two, first)
}

func listedAnswers(t suite.T, one, two store.Store, first store.TicketAnswer) {
	other := first
	other.Attempt = 2
	if _, saved, _ := two.SaveTicketAnswer(other); !saved {
		t.Error("an answer to another attempt was not saved")
	}
	listed, err := one.TicketAnswers(runOne)
	if err != nil || len(listed) != 2 || listed[0].Attempt != 1 {
		t.Errorf("the answers of the run: %+v %v", listed, err)
	}
	if none, _ := one.TicketAnswers(runTwo); len(none) != 0 {
		t.Errorf("another run has answers: %+v", none)
	}
}

// answeredPages proves the approvals no longer pending of waiting runs are listed a page at a time, and none of a run
// that is leased, or that waits for nothing any more.
func answeredPages(t suite.T, h Harness) {
	one, two := pair(t, h)
	const free = "run_3"
	for id, status := range map[string]string{
		runOne: store.RunWaiting, runTwo: store.RunCompleted, free: store.RunWaiting,
	} {
		if err := one.CreateRun(store.Run{ID: id, Status: status}); err != nil {
			t.Fatalf("creating a run: %v", err)
		}
	}
	take(t, one, "a", start().Add(time.Minute), start())
	for id, run := range map[string]string{"ap_1": runOne, "ap_2": runTwo, "ap_3": free, "ap_4": free, "ap_5": free} {
		err := one.CreateApproval(store.Approval{ID: id, RunID: run, Path: verifyPath, Status: store.ApprovalPending})
		if id != "ap_5" {
			_, _, closing := one.CloseApproval(id)
			err = errors.Join(err, closing)
		}
		if err != nil {
			t.Fatalf("making approval %s: %v", id, err)
		}
	}
	found := []string{}
	for after := int64(0); len(found) < 5; {
		page, last, err := two.AnsweredApprovals(start(), after, 1)
		if err != nil {
			t.Fatalf("listing the answered approvals: %v", err)
		}
		if len(page) == 0 {
			break
		}
		found, after = append(found, page[0].ID), last
	}
	if slices.Sort(found); !slices.Equal(found, []string{"ap_3", "ap_4"}) {
		t.Errorf("the answered approvals of waiting runs are %v", found)
	}
}

func resumePages(t suite.T, h Harness) {
	one, two := pair(t, h)
	for _, run := range []store.Run{
		{ID: runOne, Status: store.RunRunning},
		{ID: runTwo, Status: store.RunRunning},
		{ID: "run_3", Status: store.RunWaiting},
	} {
		if err := one.CreateRun(run); err != nil {
			t.Fatalf("creating a run: %v", err)
		}
	}
	take(t, one, "a", start().Add(time.Minute), start())
	lapsed, _, err := two.LapsedRuns(store.RunRunning, start(), 0, 5)
	for _, runID := range []string{runTwo, "run_3"} {
		_, _, _ = one.SaveTicketAnswer(store.TicketAnswer{RunID: runID, Path: verifyPath, Attempt: 1, At: start()})
	}
	before, _ := two.UndeliveredAnswers(store.TicketAnswer{}, 5)
	_ = one.SaveStep("run_3", verifyPath, store.StepResult{Status: events.StatusDone, Attempt: 1})
	after, _ := two.UndeliveredAnswers(store.TicketAnswer{}, 5)
	if err != nil || !slices.Equal(lapsed, []string{runTwo}) || len(before) != 1 || len(after) != 0 {
		t.Errorf("lapsed %v (%v), held answers before the step ended %d and after %d", lapsed, err, len(before),
			len(after))
	}
}

const (
	runOne     = "run_1"
	runTwo     = "run_2"
	verifyPath = "verify"
)

func start() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC) }
