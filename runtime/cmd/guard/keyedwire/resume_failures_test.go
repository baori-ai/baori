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
