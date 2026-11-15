package signin

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const tenant = memory.DefaultTenant

func (r *rig) signedIn(connection, actor string) string {
	r.t.Helper()
	if got := r.signIn(connection, actor); got.Kind != outcomeSignedIn {
		r.t.Fatalf("the sign-in gave %+v", got)
	}
	token, err := r.s.Token(context.Background(), connection, tenant, actor)
	if err != nil {
		r.t.Fatal(err)
	}
	return token
}

func TestAC4TwoConcurrentRunsRefreshOnceAndBothUseTheNewToken(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		old := r.signedIn(calendar, ann)
		hold := make(chan struct{})
		r.o.Set(func(s *vendortest.OAuthScript) { s.Hold = hold })
		r.clock.add(time.Hour)
		got := make([]string, 2)
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() { got[i], _ = r.s.Token(context.Background(), calendar, tenant, ann) })
		}
		synctest.Wait()
		close(hold)
		wg.Wait()
		if _, refreshes := r.o.Counts(); refreshes != 1 || got[0] != got[1] || got[0] == old || got[0] == "" {
			t.Fatalf("want one refresh and one new token for both, got %d and %v", refreshes, got)
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC5ARejectedRefreshMarksTheRowAndTheNextCallIsRefusedWithTheAddress(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	r.clock.add(time.Hour)
	_, err := r.s.Token(context.Background(), calendar, tenant, ann)
	var refused *Refused
	if !errors.As(err, &refused) || !refused.Again || !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("a rejected refresh gave %v", err)
	}
	if row, _ := r.row(calendar, ann); !row.NeedsSignIn {
		t.Fatal("AC-60 the row must be marked as needing sign-in")
	}
	_, err = r.s.Token(context.Background(), calendar, tenant, ann)
	if !errors.As(err, &refused) || refused.Actor != ann || refused.Address[:len(public)] != public {
		t.Fatalf("the next call gave %v", err)
	}
	if _, refreshes := r.o.Counts(); refreshes != 1 {
		t.Fatalf("the next call asked the vendor again: %d refreshes", refreshes)
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = false })
	r.signedIn(calendar, ann)
	if _, err := r.s.Token(context.Background(), calendar, tenant, ann); err != nil {
		t.Fatalf("AC-52 signing in through the address must let the next call through, got %v", err)
	}
}

func TestAC25ATokenIsRenewedOnlyInsideTheMargin(t *testing.T) {
	r := newRig(t)
	r.o.Set(func(s *vendortest.OAuthScript) { s.ExpiresIn = 3600 })
	first := r.signedIn(drive, ann)
	r.clock.add(time.Hour - Margin - time.Second)
	if got, _ := r.s.Token(context.Background(), drive, tenant, ann); got != first {
		t.Fatal("a token outside the margin was renewed")
	}
	r.clock.add(time.Second)
	at, _ := r.s.Token(context.Background(), drive, tenant, ann)
	if _, refreshes := r.o.Counts(); at == first || refreshes != 1 {
		t.Fatalf("a token at the margin must be renewed once, got %d", refreshes)
	}
}

func TestAC27AVendorDownDuringARefreshRefusesAtOnceAndStaysSignedIn(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), calendar, tenant, ann); !errors.Is(err, ErrTryAgain) {
		t.Fatalf("a vendor down gave %v", err)
	}
	if row, _ := r.row(calendar, ann); row.NeedsSignIn {
		t.Fatal("a vendor down must leave the connection signed in")
	}
}

func TestAC10ATimedOutRenewalOfASignInThatDoesNotRotateStaysSignedInAndSaysTryAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.signedIn(calendar, ann)
		r.o.Set(func(s *vendortest.OAuthScript) { s.Delay = defaultTimeout + time.Second })
		r.clock.add(time.Hour)
		_, err := r.s.Token(context.Background(), calendar, tenant, ann)
		if !errors.Is(err, ErrTryAgain) || !strings.Contains(err.Error(), "try again in a moment") {
			t.Fatalf("a timed-out renewal gave %v", err)
		}
		if row, _ := r.row(calendar, ann); row.NeedsSignIn {
			t.Fatal("a timed-out renewal of a sign-in that does not rotate must leave it signed in")
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC28ARotatedRefreshTokenReplacesTheOldOneInTheSameWrite(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	before := r.s.Secrets(calendar, tenant, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), calendar, tenant, ann); err != nil {
		t.Fatal(err)
	}
	after := r.s.Secrets(calendar, tenant, ann)
	if after[0] == before[0] || after[1] == before[1] || after[1] == "" {
		t.Fatalf("the rotated refresh token must be stored with the new access token: %v then %v", before, after)
	}
}

func TestAC65NoExpiresInUsesTheDeclaredExpiry(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	row, _ := r.row(calendar, ann)
	if want := r.clock.Now().Add(1800 * time.Second); !row.ExpiresAt.Equal(want) {
		t.Fatalf("the expiry is %v, want the declared %v", row.ExpiresAt, want)
	}
}

type lockHook struct {
	store.SignIns
	once   sync.Once
	before func()
}

func (l *lockHook) LockSignIn(connection, tenant, actor, holder string, now, until time.Time) (bool, error) {
	l.once.Do(l.before)
	return l.SignIns.LockSignIn(connection, tenant, actor, holder, now, until)
}

func TestAC4AHandleThatLosesTheRaceToTheLockTakesTheRenewedTokenAndAsksNothing(t *testing.T) {
	r := newRig(t)
	r.signedIn(calendar, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	r.clock.add(time.Hour)
	other := r.s
	var first string
	hooked := &lockHook{SignIns: r.store, before: func() {
		first, _ = other.Token(context.Background(), calendar, tenant, ann)
	}}
	r.store = hooked
	late := r.service(table())
	got, err := late.Token(context.Background(), calendar, tenant, ann)
	if err != nil || got != first || first == "" {
		t.Fatalf("the late handle gave %q, %v; the first renewed %q", got, err, first)
	}
	if _, refreshes := r.o.Counts(); refreshes != 1 {
		t.Fatalf("want one vendor refresh, got %d", refreshes)
	}
	if row, _ := r.row(calendar, ann); row.NeedsSignIn {
		t.Fatal("the row must not be marked as needing sign-in")
	}
}

// signedInAgainDuring holds a refresh at the vendor, lets the person withdraw and sign in again, then lets the
// refresh land, and gives what the call in flight got and the row the new sign-in kept.
func (r *rig) signedInAgainDuring(withdraw func()) (string, store.SignIn, error) {
	r.t.Helper()
	hold := make(chan struct{})
	r.o.Set(func(s *vendortest.OAuthScript) { s.Hold = hold })
	r.clock.add(time.Hour)
	var got string
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err = r.s.Token(context.Background(), calendar, tenant, ann)
	}()
	synctest.Wait()
	withdraw()
	r.o.Set(func(s *vendortest.OAuthScript) { s.Hold = nil })
	if out := r.signIn(calendar, ann); out.Kind != outcomeSignedIn {
		r.t.Fatalf("signing in again gave %+v", out)
	}
	fresh, _ := r.row(calendar, ann)
	close(hold)
	<-done
	return got, fresh, err
}

func TestAC66ARefreshThatLandsAfterANewSignInLeavesTheNewRowAndUsesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.signedIn(calendar, ann)
		got, fresh, err := r.signedInAgainDuring(func() { _, _ = r.store.DeleteSignIn(calendar, tenant, ann) })
		kept, _ := r.row(calendar, ann)
		if kept.Sealed != fresh.Sealed || kept.NeedsSignIn {
			t.Fatal("a refresh of the withdrawn sign-in overwrote the new one")
		}
		now, nowErr := r.s.Token(context.Background(), calendar, tenant, ann)
		if err != nil || nowErr != nil || got != now || got == "" {
			t.Fatalf("the call in flight must use the new sign-in, got %q, %v; the row gives %q, %v", got, err, now, nowErr)
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC60ARefusedRefreshThatLandsAfterANewSignInDoesNotMarkTheNewRow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.signedIn(calendar, ann)
		got, fresh, err := r.signedInAgainDuring(func() {
			if _, werr := r.s.Withdraw(context.Background(), calendar, tenant, ann, ann); werr != nil {
				t.Fatal(werr)
			}
		})
		kept, _ := r.row(calendar, ann)
		if kept.Sealed != fresh.Sealed || kept.NeedsSignIn {
			t.Fatal("a refused refresh of the withdrawn sign-in marked the new one")
		}
		if now, _ := r.s.Token(context.Background(), calendar, tenant, ann); err != nil || got != now || got == "" {
			t.Fatalf("the call in flight must use the new sign-in, got %q, %v", got, err)
		}
		r.o.Close()
		synctest.Wait()
	})
}
