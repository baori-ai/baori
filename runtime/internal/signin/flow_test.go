package signin

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func TestAC19TheAuthorizeAddressCarriesAStateAndAnS256ChallengeAndOnlyTheDeclaredScopes(t *testing.T) {
	r := newRig(t)
	address, err := r.s.Start(r.link(calendar, ann))
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(address)
	query := parsed.Query()
	if query.Get("code_challenge_method") != "S256" || len(query.Get("state")) < 30 || query.Get("code_challenge") == "" {
		t.Fatalf("the authorize address is %s", address)
	}
	if query.Get("scope") != "read write" || query.Get("redirect_uri") != public+BackPath ||
		strings.Contains(address, "code_verifier") || strings.Contains(address, "plain") {
		t.Fatalf("AC-38 AC-20 the address must hold the declared scopes and the public redirect only: %s", address)
	}
}

func TestAC1AWrongStateIsRefusedAndNothingIsStored(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, ann, "")
	back.Set("state", "not-the-state")
	if got := r.s.Back(context.Background(), back); got.Kind != outcomeExpired {
		t.Fatalf("a wrong state gave %+v", got)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a wrong state stored a sign-in: %v", err)
	}
}

func TestAC2AC22AReplayedStateShowsDoneAndLeavesTheTokenUnchanged(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, ann, "")
	if got := r.s.Back(context.Background(), back); got.Kind != outcomeSignedIn || got.Connection != calendar {
		t.Fatalf("the sign-in gave %+v", got)
	}
	before, _ := r.row(calendar, ann)
	for range 2 {
		if got := r.s.Back(context.Background(), back); got.Kind != outcomeAlready {
			t.Fatalf("a reload gave %+v", got)
		}
	}
	after, _ := r.row(calendar, ann)
	if before.Sealed != after.Sealed {
		t.Fatal("a replayed state changed the stored token")
	}
	if exchanges, _ := r.o.Counts(); exchanges != 1 {
		t.Fatalf("AC-3 a replayed state reached the vendor: %d exchanges", exchanges)
	}
}

func TestAC3AReplayedCodeIsRefusedByTheVendorAndNothingNewIsStored(t *testing.T) {
	r := newRig(t)
	first, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(first, ann, "")
	r.s.Back(context.Background(), back)
	second, _ := r.s.Start(r.link(calendar, ann))
	again := r.approve(second, ann, "")
	again.Set("code", back.Get("code"))
	before, _ := r.row(calendar, ann)
	if got := r.s.Back(context.Background(), again); got.Kind != outcomeRefused {
		t.Fatalf("a replayed code gave %+v", got)
	}
	after, _ := r.row(calendar, ann)
	if before.Sealed != after.Sealed {
		t.Fatal("AC-21 a failed sign-in touched the earlier one")
	}
}

func TestAC18AnExpiredPendingSignInAnExpiredLinkAndABrokenVerifierAreRefused(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, ann, "")
	r.clock.add(LinkLife + time.Second)
	if got := r.s.Back(context.Background(), back); got.Kind != outcomeExpired {
		t.Fatalf("an expired pending sign-in gave %+v", got)
	}
	link := r.link(calendar, ann)
	r.clock.add(LinkLife)
	if _, err := r.s.Start(link); err == nil {
		t.Fatal("AC-33 an expired link started a sign-in")
	}
	_ = r.store.SavePending(store.Pending{
		Kind: store.PendingState, Digest: digest("s"), Connection: calendar,
		Tenant: memory.DefaultTenant, Actor: ann, Verifier: "broken", ExpiresAt: r.clock.Now().Add(time.Minute),
	})
	if got := r.s.Back(context.Background(), url.Values{"state": {"s"}, "code": {"c"}}); got.Kind != outcomeRefused {
		t.Fatalf("a missing verifier gave %+v", got)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused sign-in stored a row: %v", err)
	}
}

func TestAC33ALinkStartsOneSignInOnlyAndAC23TwoTabsCompleteOnce(t *testing.T) {
	r := newRig(t)
	link := r.link(calendar, ann)
	address, err := r.s.Start(link)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Start(link); err == nil {
		t.Fatal("a link started a second sign-in")
	}
	back := r.approve(address, ann, "")
	tab := r.approve(address, ann, "")
	if r.s.Back(context.Background(), back).Kind != outcomeSignedIn {
		t.Fatal("the first tab did not complete")
	}
	if got := r.s.Back(context.Background(), tab); got.Kind != outcomeAlready {
		t.Fatalf("the second tab gave %+v", got)
	}
}

func TestAC21ADenialIsCancelledAndAC37FewerScopesAreRefusedWithNothingStored(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	if got := r.s.Back(context.Background(), r.approve(address, ann, "&deny=1")); got.Kind != outcomeCancelled {
		t.Fatalf("a denial gave %+v", got)
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Granted = []string{readScope} })
	got := r.signIn(calendar, ann)
	if got.Kind != outcomeMissing || !slices.Equal(got.Missing, []string{writeScope}) {
		t.Fatalf("fewer scopes gave %+v", got)
	}
	if _, err := r.row(calendar, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a sign-in with fewer scopes was stored: %v", err)
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Granted = []string{writeScope, readScope, "extra"} })
	if r.signIn(calendar, ann).Kind != outcomeSignedIn {
		t.Fatal("every scope granted must sign in")
	}
	row, _ := r.row(calendar, ann)
	if !slices.Equal(row.Scopes, []string{writeScope, readScope, "extra"}) {
		t.Fatalf("AC-38 the row must record the granted set, got %v", row.Scopes)
	}
}

func TestAC34TheActorComesFromTheLinkNeverFromTheQuery(t *testing.T) {
	r := newRig(t)
	address, _ := r.s.Start(r.link(calendar, ann))
	back := r.approve(address, bob, "&actor=bob")
	back.Set("actor", bob)
	if r.s.Back(context.Background(), back).Kind != outcomeSignedIn {
		t.Fatal("the sign-in did not complete")
	}
	if _, err := r.row(calendar, bob); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a query value named whose sign-in it is")
	}
	if _, err := r.row(calendar, ann); err != nil {
		t.Fatalf("the sign-in must be kept under the link's actor: %v", err)
	}
}

func TestAC59AnInstallationSignInIsOneRowUnderTheFixedActor(t *testing.T) {
	r := newRig(t)
	for range 2 {
		if r.signIn(drive, ann).Kind != outcomeSignedIn {
			t.Fatal("the installation sign-in did not complete")
		}
	}
	rows, _ := r.store.ListSignIns(drive, memory.DefaultTenant, "", 10)
	if len(rows) != 1 || rows[0].Actor != store.InstallationActor {
		t.Fatalf("want one installation row, got %+v", rows)
	}
	if _, err := r.s.MintLink("keyed", memory.DefaultTenant, ann); err == nil {
		t.Fatal("a connection with no person sign-in minted a link")
	}
}
