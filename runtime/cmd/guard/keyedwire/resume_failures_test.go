package keyedwire

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

var errAway = errors.New("the run database is away")

// halting is a run database that takes no change of a run and frees no lease.
type halting struct{ store.Store }

func (halting) UpdateRun(store.Run) error { return errAway }

func (h halting) FreeLease(scope, key, holder string) (bool, error) {
	_, err := h.Store.FreeLease(scope, key, holder)
	return false, errors.Join(err, errAway)
}

// @obligation AC-105 AC-106
func TestAC105ARunThatCannotBeMarkedIsHandedToNobodyAndStaysFree(t *testing.T) {
	o := newTown(t)
	run, _ := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	hands := two.hands
	hands.Runs = halting{Store: o.runs}
	if !hands.Owns(t.Context(), o.run(run)) {
		t.Fatal("AC-105 a run of another version was taken by the live one")
	}
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunWaiting {
		t.Errorf("AC-105 the run is %s after %v", o.run(run).Status, asked)
	}
	if held, found, err := o.runs.HeldLease(store.LeaseRun, run, time.Now()); err != nil || found {
		t.Errorf("AC-105 the lease is still held by %q, %v", held.Holder, err)
	}
}

func TestAC105ARunAnotherPartOwnsIsNeverHandedOver(t *testing.T) {
	o := newTown(t)
	run, _ := o.waiting(o.publish("1", firstDigest, schemaNow))
	hands := o.publish("2", secondDigest, schemaNow).hands
	hands.Next = func(context.Context, store.Run) bool { return true }
	if !hands.Owns(t.Context(), o.run(run)) {
		t.Fatal("AC-105 a run another part owns was left to the live version")
	}
	if asked, _ := o.lambda.seen(); len(asked) != 0 {
		t.Errorf("AC-105 it was handed over: %v", asked)
	}
}

func TestAC105AResumeThatNamesNoRunOrCannotFreeItsLeaseStartsNothing(t *testing.T) {
	o := newTown(t)
	one := o.publish("1", firstDigest, schemaNow)
	run, _ := o.waiting(one)
	resume := one.hands.Keyed()[wakes.ResumePrefix]
	if err := resume(t.Context(), "nothing"); err == nil {
		t.Error("AC-105 a resume of no run was done")
	}
	wake, err := wakes.ForResume(run, "1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	hands := one.hands
	hands.Runs = halting{Store: o.runs}
	if err := hands.Resume(t.Context(), wake.Name); !errors.Is(err, errAway) {
		t.Errorf("AC-105 a lease that cannot be freed gave %v", err)
	}
	if (Versions{}).Keyed() != nil {
		t.Error("AC-105 a guard that keeps no runs takes resumes")
	}
}

// AC-106: what cannot be read or reached parks nothing: the run stays running with its lease free for the next sweep.
//
// @obligation AC-106
func TestAC106AHandOverThatFailedIsTriedAgainByTheNextSweep(t *testing.T) {
	o := newTown(t)
	run, approval := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	o.unread = errors.New("the run database is away")
	if _, err := two.e.Answer(approval, approved()); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunRunning {
		t.Fatalf("the run is %s after %v", o.run(run).Status, asked)
	}
	o.unread = nil
	if err := two.e.ResumeLapsed(); err != nil {
		t.Fatal(err)
	}
	two.e.Wait()
	if asked, _ := o.lambda.seen(); len(asked) != 1 || len(two.worker.Calls()) != 0 {
		t.Fatalf("the sweep invoked %v", asked)
	}
}

// AC-105: a hand-over waits while another process holds the run, leaves a run that ended meanwhile, and gives up when
// the work ends.
//
// @obligation AC-105
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC105AHandOverWaitsForTheRunAndLeavesOneThatEnded(t *testing.T) {
	o := newTown(t)
	run, _ := o.waiting(o.publish("1", firstDigest, schemaNow))
	two := o.publish("2", secondDigest, schemaNow)
	now := time.Now()
	lease := store.Lease{Scope: store.LeaseRun, Key: run, Holder: "guard_other", Until: now.Add(time.Minute)}
	if _, taken, err := o.runs.TakeLease(lease, now); err != nil || !taken {
		t.Fatal(taken, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*lookAgain/2)
	defer cancel()
	before := o.run(run)
	if !two.hands.Owns(ctx, before) || o.run(run).Status != store.RunWaiting {
		t.Fatal("the run was taken from the process that holds it")
	}
	ended := before
	ended.Status = store.RunStopped
	if err := o.runs.UpdateRun(ended); err != nil {
		t.Fatal(err)
	}
	if freed, err := o.runs.FreeLease(store.LeaseRun, run, "guard_other"); err != nil || !freed {
		t.Fatal(freed, err)
	}
	if !two.hands.Owns(t.Context(), before) {
		t.Fatal("a run of another version was not left alone")
	}
	if asked, _ := o.lambda.seen(); len(asked) != 0 || o.run(run).Status != store.RunStopped {
		t.Fatalf("a run that ended was handed over: %v", asked)
	}
}
