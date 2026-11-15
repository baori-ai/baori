package signin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	zendesk       = "zendesk-tickets"
	zendeskScopes = "read tickets:read tickets:write"
)

// zendeskRig is a rig whose table also holds a connection signed in as the Zendesk package declares it: scopes on
// every token request, a refresh token that rotates, and Zendesk's own revoke of the access token by DELETE.
func zendeskRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.s = r.service(zendeskTable(vendorHost))
	return r
}

func zendeskTable(revokeHost string) *connections.Table {
	tab := table()
	declared := personSignIn()
	declared.Scopes = []string{"read", "tickets:read", "tickets:write"}
	declared.TokenScope, declared.RotatesRefresh = true, true
	declared.Revoke = "https://" + revokeHost + "/api/v2/oauth/tokens/current"
	declared.RevokeMethod = connections.RevokeDelete
	held := tab.Connections[drive]
	held.Driver, held.SignIn = "zendesk", declared
	tab.Connections[zendesk] = held
	return tab
}

// heldRow reads the row a sign-in is kept under, the installation's own for a connection that is not the end user's.
func (r *rig) heldRow(connection, actor string) (store.SignIn, error) {
	key := r.s.rowOf(connection, tenant, actor)
	return r.store.ReadSignIn(key.connection, key.tenant, key.actor)
}

func TestAC6TheCodeExchangeAndTheRefreshCarryExactlyTheDeclaredScopes(t *testing.T) {
	r := zendeskRig(t)
	r.o.Set(func(s *vendortest.OAuthScript) { s.RequireScope, s.Rotate = true, true })
	r.signedIn(zendesk, ann)
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), zendesk, tenant, ann); err != nil {
		t.Fatal(err)
	}
	if got := r.o.TokenScopes(); !slices.Equal(got, []string{zendeskScopes, zendeskScopes}) {
		t.Fatalf("the token requests carried %q", got)
	}
}

func TestAC6ATokenRequestWithoutScopeGets400FromTheFixture(t *testing.T) {
	r := zendeskRig(t)
	r.o.Set(func(s *vendortest.OAuthScript) { s.RequireScope = true })
	if got := r.signIn(drive, ann); got.Kind == outcomeSignedIn {
		t.Fatalf("a token request with no scope signed in: %+v", got)
	}
	if _, err := r.heldRow(drive, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a refused exchange stored a sign-in: %v", err)
	}
}

func TestAC7ASignInThatDoesNotOptInSendsNoScopeOnItsTokenRequests(t *testing.T) {
	r := zendeskRig(t)
	r.signedIn(drive, ann)
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), drive, tenant, ann); err != nil {
		t.Fatal(err)
	}
	if got := r.o.TokenScopes(); !slices.Equal(got, []string{"", ""}) {
		t.Fatalf("a sign-in with no tokenScope sent %q", got)
	}
}

func TestAC8AnInvalidScopeLeavesItNotSignedInWithARetryAndTheEarlierSignInUntouched(t *testing.T) {
	r := zendeskRig(t)
	r.signedIn(zendesk, ann)
	before, _ := r.heldRow(zendesk, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.InvalidScope = true })
	got := r.signIn(zendesk, ann)
	if got.Kind != outcomeRefused || !strings.Contains(strings.Join(outcomePage(got).Lines, " "), "again") {
		t.Fatalf("an invalid_scope answer gave %+v", got)
	}
	after, _ := r.heldRow(zendesk, ann)
	if string(after.Sealed) != string(before.Sealed) || after.NeedsSignIn {
		t.Fatal("an invalid_scope answer changed the earlier sign-in")
	}
	address, _ := r.s.Start(r.link(zendesk, bob))
	if got := r.s.Back(context.Background(), r.approve(address, bob, "&deny=1")); got.Kind != outcomeCancelled {
		t.Fatalf("a denial gave %+v", got)
	}
	if denied, _ := r.heldRow(zendesk, bob); string(denied.Sealed) != string(before.Sealed) {
		t.Fatal("a denial changed the earlier sign-in")
	}
}

func TestAC9ARotatedRefreshTokenReplacesTheOldOneAndTheOldOneFailsCleanly(t *testing.T) {
	r := zendeskRig(t)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	r.signedIn(zendesk, ann)
	before := r.s.Secrets(zendesk, tenant, ann)
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), zendesk, tenant, ann); err != nil {
		t.Fatal(err)
	}
	after := r.s.Secrets(zendesk, tenant, ann)
	if after[1] == before[1] || after[1] == "" {
		t.Fatalf("the rotated refresh token was not stored: %v then %v", before, after)
	}
	found, _ := r.heldRow(zendesk, ann)
	_, err := r.s.refresh(context.Background(), r.s.rowOf(zendesk, tenant, ann), found, held{Refresh: before[1]})
	if !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("the spent refresh token gave %v", err)
	}
}

func TestAC10ARenewalWhoseAnswerIsLostNeedsSignInAndTheDeadTokenIsNotSentAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := zendeskRig(t)
		r.signedIn(zendesk, ann)
		r.o.Set(func(s *vendortest.OAuthScript) { s.Delay = defaultTimeout + time.Second })
		r.clock.add(time.Hour)
		if _, err := r.s.Token(context.Background(), zendesk, tenant, ann); !errors.Is(err, ErrNeedsSignIn) {
			t.Fatalf("a lost renewal gave %v", err)
		}
		if row, _ := r.heldRow(zendesk, ann); !row.NeedsSignIn {
			t.Fatalf("a lost renewal must mark the connection as needing sign-in: %+v", row)
		}
		if _, err := r.s.Token(context.Background(), zendesk, tenant, ann); !errors.Is(err, ErrNeedsSignIn) {
			t.Fatalf("the next call gave %v", err)
		}
		if _, refreshes := r.o.Counts(); refreshes != 1 {
			t.Fatalf("the dead refresh token was sent %d times", refreshes)
		}
		r.o.Close()
		synctest.Wait()
	})
}

func TestAC11ADisconnectSendsZendesksDeleteWithTheCurrentAccessTokenAndClearsTheSignIn(t *testing.T) {
	r := zendeskRig(t)
	access := r.signedIn(zendesk, ann)
	done, err := r.s.Withdraw(context.Background(), zendesk, tenant, ann, "owner")
	if err != nil || !done.Found || done.Revoke != RevokeDone {
		t.Fatalf("the withdrawal gave %+v %v", done, err)
	}
	if got := r.o.Revoked(); !slices.Equal(got, []string{access}) {
		t.Fatalf("the revoke carried %d tokens, want the current access token", len(got))
	}
	if _, err := r.heldRow(zendesk, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the sign-in is still stored: %v", err)
	}
}

func TestAC12ADisconnectZendeskCannotConfirmStillClearsTheSignInAndSaysSo(t *testing.T) {
	r := zendeskRig(t)
	r.signedIn(zendesk, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	done, err := r.s.Withdraw(context.Background(), zendesk, tenant, ann, "owner")
	if err != nil || done.Revoke != RevokeUnreachable {
		t.Fatalf("a revoke Zendesk could not take gave %+v %v", done, err)
	}
	if _, err := r.heldRow(zendesk, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the sign-in is still stored: %v", err)
	}
	if line := revokeLine(done.Revoke); line == "" {
		t.Fatal("the confirmation must say the tool could not be reached to revoke")
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = false })
	r.signedIn(zendesk, bob)
	r.s = r.service(zendeskTable("elsewhere.test"))
	if done, _ := r.s.Withdraw(context.Background(), zendesk, tenant, bob, "owner"); done.Revoke != RevokeUnreachable {
		t.Fatalf("a revoke address off the hosts gave %+v", done)
	}
}

func TestAC11AC35DoctorStatesShowALapsedOrWithdrawnZendeskSignInWithItsSignInAddress(t *testing.T) {
	r := zendeskRig(t)
	way := r.s.cfg.Public + StartPath + "?link="
	shown := func(when string) {
		t.Helper()
		got := r.s.States(tenant, nil)
		at := slices.IndexFunc(got, func(one State) bool { return one.Connection == zendesk })
		if at < 0 || got[at].State != StateNeeds || !strings.HasPrefix(got[at].Address, way) {
			t.Fatalf("%s doctor shows %+v", when, got)
		}
	}
	r.signedIn(zendesk, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = true })
	r.clock.add(time.Hour)
	if _, err := r.s.Token(context.Background(), zendesk, tenant, ann); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("a lapsed refresh gave %v", err)
	}
	shown("after a lapsed sign-in")
	r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh = false })
	r.signedIn(zendesk, ann)
	if done, err := r.s.Withdraw(context.Background(), zendesk, tenant, ann, "owner"); err != nil || !done.Found {
		t.Fatalf("the withdrawal gave %+v %v", done, err)
	}
	shown("after a withdrawal")
}
