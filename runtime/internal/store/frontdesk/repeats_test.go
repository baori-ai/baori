package frontdesk_test

import (
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

// onDesk gives a store whose repeat keys and rate limits live on an in-process desk, and the desk's clock.
func onDesk(desk frontdesk.Desk) store.Store {
	return (&frontdesk.Cards{Desk: desk, Tenant: "t1", Now: time.Now}).Wrap(memory.New())
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func repeatOf(scope string, expires time.Time) store.Repeat {
	return store.Repeat{Scope: scope, Key: "delivery-1", Digest: "d1", Expires: expires}
}

const started = "run-1"

// claimOnce claims, repeats, settles and forgets one key in a scope.
func claimOnce(t *testing.T, s store.Store, scope string, at time.Time) {
	t.Helper()
	lease := at.Add(time.Minute)
	if _, claimed, err := s.ClaimRepeat(repeatOf(scope, lease), at); !claimed || err != nil {
		t.Fatalf("the first %s claim gave %v %v", scope, claimed, err)
	}
	if held, claimed, err := s.ClaimRepeat(repeatOf(scope, lease), at); claimed || err != nil || held.RunID != "" {
		t.Fatalf("a repeat %s claim gave %+v %v %v", scope, held, claimed, err)
	}
	settleOnce(t, s, scope, at, lease)
}

// settleOnce settles a claimed key once, then forgets its lease, which keeps the settled run.
func settleOnce(t *testing.T, s store.Store, scope string, at, lease time.Time) {
	t.Helper()
	settled := repeatOf(scope, at.Add(time.Hour))
	settled.RunID = started
	if kept, err := s.SettleRepeat(settled, lease); !kept || err != nil {
		t.Fatalf("settling gave %v %v", kept, err)
	}
	if kept, _ := s.SettleRepeat(settled, lease); kept {
		t.Fatal("a settled claim was settled again")
	}
	if held, _, _ := s.ClaimRepeat(repeatOf(scope, lease), at); held.RunID != started {
		t.Fatalf("a repeat after the start replays %+v", held)
	}
	if err := s.ForgetRepeat(scope, "delivery-1", lease); err != nil {
		t.Fatal(err)
	}
	if held, found, _ := s.Repeat(scope, "delivery-1", at); !found || held.RunID != started {
		t.Fatal("forgetting a lease that settled dropped the run")
	}
}

// AC-11: a wake or delivery that repeats inside its window is claimed once, and replays the run it started.
func TestAC11ARepeatInsideItsWindowIsClaimedOnce(t *testing.T) {
	c := &clock{at: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	s := onDesk(frontdesk.NewInside(c.now))
	for _, scope := range []string{frontdesk.WakeScope, "webhook:orders"} {
		claimOnce(t, s, scope, c.at)
	}
	lease := c.at.Add(time.Minute)
	_, _, _ = s.ClaimRepeat(repeatOf("other", lease), c.at)
	if err := s.ForgetRepeat("other", "delivery-1", lease); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := s.Repeat("other", "delivery-1", c.at); found {
		t.Fatal("a forgotten pending claim is still held")
	}
}

// AC-11: a rate limit window lets its allowance through, refuses the next call until the window ends, then restarts
// with the same allowance; a check spends nothing.
func TestAC11ARateLimitWindowRestartsWithTheSameAllowance(t *testing.T) {
	c := &clock{at: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	s := onDesk(frontdesk.NewInside(c.now))
	take := func(spend bool) store.Taken {
		take := store.Take{ID: "k\x00/refund", Interval: 12 * time.Second, Burst: 5, Now: c.at, Spend: spend}
		taken, err := s.TakeToken(take)
		if err != nil {
			t.Fatal(err)
		}
		return taken
	}
	for window := range 2 {
		if !take(false).OK {
			t.Fatalf("window %d: a check before any call was refused", window)
		}
		for call := range 5 {
			if !take(true).OK {
				t.Fatalf("window %d: call %d of the allowance of 5 was refused", window, call+1)
			}
		}
		refused, checked := take(true), take(false)
		if refused.OK || refused.Wait != time.Minute || checked.OK {
			t.Fatalf("window %d: the sixth call gave %+v and a check %+v", window, refused, checked)
		}
		c.at = c.at.Add(time.Minute)
	}
}

// AC-12: a repeat key or rate limit on a desk that cannot be reached is refused, never let through.
func TestAC12RepeatsAndLimitsOnAnUnreachableDeskAreRefused(t *testing.T) {
	s := onDesk(broken{})
	now := time.Now()
	_, claimed, claim := s.ClaimRepeat(repeatOf("webhook:orders", now.Add(time.Minute)), now)
	taken, take := s.TakeToken(store.Take{ID: "k", Interval: time.Second, Burst: 1, Now: now, Spend: true})
	_, checked := s.TakeToken(store.Take{ID: "k", Interval: time.Second, Burst: 1, Now: now})
	_, _, read := s.Repeat("webhook:orders", "delivery-1", now)
	settled, settle := s.SettleRepeat(repeatOf("webhook:orders", now), now)
	for _, err := range []error{claim, take, checked, read, settle} {
		if !errors.Is(err, frontdesk.ErrUnreachable) {
			t.Fatalf("an unreachable desk gave %v", err)
		}
	}
	if claimed || taken.OK || settled || s.SaveRepeat(repeatOf("w", now.Add(time.Minute))) == nil {
		t.Fatal("an unreachable desk let a call through")
	}
	if s.ForgetRepeat("webhook:orders", "delivery-1", now) == nil {
		t.Fatal("forgetting on an unreachable desk was not reported")
	}
}
