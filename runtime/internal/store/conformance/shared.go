package conformance

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// burst is the room of the bucket the shared checks race: one token a minute, five at once.
const burst = 5

// repeatScope holds the NUL a real scope holds between the caller and the route.
const repeatScope = "key:k1\x00http /refund"

func shared(t suite.T, h Harness) {
	t.Helper()
	t.Run("22 TD-01M75WA8BM AC-25 of two guards claiming one repeat key exactly one claims it", func(t suite.T) {
		s := fresh(t, h)
		claimRace(t, s, h.second(t, s))
	})
	t.Run("23 TD-01M75WA8BM a failed start lets its claim go and a record with a run stays", func(t suite.T) {
		claimLetGo(t, fresh(t, h))
	})
	t.Run("24 TD-01M75WA8Y1 AC-27 two guards taking from one bucket admit one burst", func(t suite.T) {
		s := fresh(t, h)
		bucketRace(t, s, h.second(t, s))
	})
	t.Run("25 TD-01M75WA8Y1 AC-26 a spent bucket is not refilled and a repeat replays after a reopen", func(t suite.T) {
		durable(t, h)
		keptAfterReopen(t, h)
	})
	t.Run("26 TD-01M7CQJ7W62 AC-17 AC-12 crashed-pending-claim-taken-over-after-lease by exactly one guard",
		func(t suite.T) {
			s := fresh(t, h)
			leaseTakenOver(t, s, h.second(t, s))
		})
	t.Run("27 TD-01M7CQJ7W62 AC-17 AC-12 a claim taken over is neither settled nor let go by its old holder",
		func(t suite.T) {
			s := fresh(t, h)
			takenOverStaysTaken(t, s, h.second(t, s))
		})
	t.Run("28 B9a AC-90 of two guards claiming one wake's route and time exactly one claims it", func(t suite.T) {
		s := fresh(t, h)
		wakeRace(t, s, h.second(t, s))
	})
}

// second gives another handle on the store's database, open beside it, or the store itself when the driver opens one.
func (h Harness) second(t suite.T, s store.Store) store.Store {
	t.Helper()
	if h.Second == nil {
		return s
	}
	other := h.Second(t.Testing(), s)
	t.Cleanup(func() { _ = other.Close() })
	return other
}

func claimOf(round int) store.Repeat {
	return store.Repeat{
		Scope: repeatScope, Key: fmt.Sprintf("idem-%d", round), Digest: "d", Expires: noon().Add(time.Hour),
	}
}

func claimRace(t suite.T, s, other store.Store) {
	t.Helper()
	guards := [2]store.Store{s, other}
	for round := range rounds {
		results := race(func(who int) error {
			held, claimed, err := guards[who].ClaimRepeat(claimOf(round), noon())
			if err != nil || claimed {
				return err
			}
			if held.Digest != "d" || held.RunID != "" {
				return fmt.Errorf("the losing claim read %+v, want the pending claim", held)
			}
			return errNotClaimed
		})
		oneWon(t, round, results, errNotClaimed)
	}
}

// wakeRace races two guards on the claim a route wake takes of its route and time, under the wake scope.
func wakeRace(t suite.T, s, other store.Store) {
	t.Helper()
	guards := [2]store.Store{s, other}
	for round := range rounds {
		claim := store.Repeat{
			Scope: "wake", Key: fmt.Sprintf("route-0a1b2c@2026-11-18T09:00:00Z#%d", round), Expires: noon().Add(48 * time.Hour),
		}
		results := race(func(who int) error {
			_, claimed, err := guards[who].ClaimRepeat(claim, noon())
			if err != nil || claimed {
				return err
			}
			return errNotClaimed
		})
		oneWon(t, round, results, errNotClaimed)
	}
}

func claimLetGo(t suite.T, s store.Store) {
	t.Helper()
	if _, claimed, err := s.ClaimRepeat(claimOf(0), noon()); !claimed || err != nil {
		t.Fatalf("the first claim gave %v and %v", claimed, err)
	}
	must(t, s.ForgetRepeat(repeatScope, "idem-0", claimOf(0).Expires))
	if _, claimed, err := s.ClaimRepeat(claimOf(0), noon()); !claimed || err != nil {
		t.Fatalf("the key was not free again after its claim was let go: %v and %v", claimed, err)
	}
	started := claimOf(0)
	started.RunID = "r1"
	must(t, s.SaveRepeat(started))
	must(t, s.ForgetRepeat(repeatScope, "idem-0", claimOf(0).Expires))
	held, claimed, err := s.ClaimRepeat(claimOf(0), noon())
	if claimed || err != nil || held.RunID != "r1" {
		t.Fatalf("a record with a run was let go: %+v, %v and %v", held, claimed, err)
	}
	if _, claimed, err := s.ClaimRepeat(claimOf(0), noon().Add(2*time.Hour)); !claimed || err != nil {
		t.Fatalf("an expired record still held the key: %v and %v", claimed, err)
	}
}

func takeOf(spend bool) store.Take {
	return store.Take{ID: "key:k1\x00http\x00/refund", Interval: time.Minute, Burst: burst, Now: noon(), Spend: spend}
}

func bucketRace(t suite.T, s, other store.Store) {
	t.Helper()
	guards := [2]store.Store{s, other}
	var admitted atomic.Int64
	for range burst {
		race(func(who int) error {
			taken, err := guards[who].TakeToken(takeOf(true))
			if taken.OK {
				admitted.Add(1)
			}
			return err
		})
	}
	if admitted.Load() != burst {
		t.Fatalf("two guards admitted %d calls on one bucket, want one burst of %d", admitted.Load(), burst)
	}
	if taken, err := other.TakeToken(takeOf(false)); taken.OK || taken.Wait != time.Minute || err != nil {
		t.Fatalf("a check after the burst gave %+v and %v, want a wait of a minute", taken, err)
	}
}

func keptAfterReopen(t suite.T, h Harness) {
	t.Helper()
	s := h.Fresh(t.Testing())
	for range burst {
		if taken, err := s.TakeToken(takeOf(true)); !taken.OK || err != nil {
			t.Fatalf("a take within the burst gave %+v and %v", taken, err)
		}
	}
	started := claimOf(0)
	started.RunID = "r1"
	must(t, s.SaveRepeat(started))
	again := reopen(t, h, s)
	if taken, err := again.TakeToken(takeOf(true)); taken.OK || err != nil {
		t.Fatalf("after the reopen the spent bucket gave %+v and %v, want it still spent", taken, err)
	}
	if held, claimed, err := again.ClaimRepeat(claimOf(0), noon()); claimed || held.RunID != "r1" || err != nil {
		t.Fatalf("after the reopen the repeat key gave %+v, %v and %v, want the first run", held, claimed, err)
	}
}

// lease is how long a pending claim of the lease checks holds its key: a short lease, as the door gives it.
const lease = 30 * time.Second

func leasedClaimOf(round int, at time.Time) store.Repeat {
	claim := claimOf(round)
	claim.Expires = at.Add(lease)
	return claim
}

// leaseTakenOver leaves a pending claim as a start that crashed leaves it, then has two guards claim the key: within
// the lease both are refused the pending claim, and past it exactly one takes the key over.
func leaseTakenOver(t suite.T, s, other store.Store) {
	t.Helper()
	guards := [2]store.Store{s, other}
	for round := range rounds {
		if _, claimed, err := s.ClaimRepeat(leasedClaimOf(round, noon()), noon()); !claimed || err != nil {
			t.Fatalf("round %d: the first claim gave %v and %v", round, claimed, err)
		}
		within := noon().Add(lease - time.Second)
		if held, claimed, err := other.ClaimRepeat(leasedClaimOf(round, within), within); claimed || err != nil ||
			held.RunID != "" {
			t.Fatalf("round %d: a claim within the lease gave %+v, %v and %v, want the pending claim", round, held,
				claimed, err)
		}
		past := noon().Add(lease + time.Second)
		results := race(func(who int) error {
			_, claimed, err := guards[who].ClaimRepeat(leasedClaimOf(round, past), past)
			if err != nil || claimed {
				return err
			}
			return errNotClaimed
		})
		oneWon(t, round, results, errNotClaimed)
	}
}

// takenOverStaysTaken has a first guard claim a key and a second take it over past the lease; the first guard's late
// settle and let-go then change nothing, and only the second guard's own claim settles.
func takenOverStaysTaken(t suite.T, s, other store.Store) {
	t.Helper()
	first, past := leasedClaimOf(0, noon()), noon().Add(lease+time.Second)
	second := leasedClaimOf(0, past)
	if _, claimed, err := s.ClaimRepeat(first, noon()); !claimed || err != nil {
		t.Fatalf("the first claim gave %v and %v", claimed, err)
	}
	if _, claimed, err := other.ClaimRepeat(second, past); !claimed || err != nil {
		t.Fatalf("the claim past the lease gave %v and %v", claimed, err)
	}
	oldHolderChangesNothing(t, s, first, second, past)
	kept := second
	kept.RunID, kept.Expires = "r-kept", past.Add(time.Hour)
	if settled, err := other.SettleRepeat(kept, second.Expires); !settled || err != nil {
		t.Fatalf("the holder could not settle its claim: %v and %v", settled, err)
	}
	if held, found, err := s.Repeat(repeatScope, "idem-0", past.Add(time.Minute)); !found || err != nil ||
		held.RunID != "r-kept" {
		t.Fatalf("the settled record: %+v, %v and %v", held, found, err)
	}
}

// oldHolderChangesNothing has the holder of a claim taken over settle and let it go late, and checks the claim that
// took it over still holds the key.
func oldHolderChangesNothing(t suite.T, s store.Store, first, second store.Repeat, past time.Time) {
	t.Helper()
	late := first
	late.RunID, late.Expires = "r-late", noon().Add(time.Hour)
	if settled, err := s.SettleRepeat(late, first.Expires); settled || err != nil {
		t.Fatalf("the old holder settled a claim taken over: %v and %v", settled, err)
	}
	must(t, s.ForgetRepeat(repeatScope, "idem-0", first.Expires))
	if held, claimed, err := s.ClaimRepeat(leasedClaimOf(0, past), past.Add(time.Second)); claimed || err != nil ||
		held.RunID != "" || !held.Expires.Equal(second.Expires) {
		t.Fatalf("the taken-over claim did not hold: %+v, %v and %v", held, claimed, err)
	}
}
