package signin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	gitHub    = "github"
	readUser  = "read:user"
	repoScope = "repo"
)

// gitHubRig is a rig whose table also holds a connection signed in as the GitHub package declares it: GitHub's
// authorize and token paths, granted scopes read comma-separated, and the grant revoke with client basic auth.
func gitHubRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	tab := table()
	declared := personSignIn()
	declared.Authorize = "https://" + vendorHost + "/login/oauth/authorize"
	declared.Token = "https://" + vendorHost + "/login/oauth/access_token"
	declared.Revoke = "https://" + vendorHost + "/applications/{client_id}/grant"
	declared.Scopes = []string{repoScope, readUser}
	declared.RevokeMethod, declared.RevokeAuth = connections.RevokeDelete, connections.RevokeClientBasic
	declared.GrantedScope, declared.RotatesRefresh = connections.ScopeComma, true
	held := tab.Connections[drive]
	held.Driver, held.SignIn = gitHub, declared
	held.Headers = map[string]string{"User-Agent": "baori-guard"}
	tab.Connections[gitHub] = held
	r.s = r.service(tab)
	r.o.Set(func(s *vendortest.OAuthScript) { s.CommaScope = true })
	return r
}

func TestAC22AGitHubAnswerListingEveryScopeCommaSeparatedSignsIn(t *testing.T) {
	r := gitHubRig(t)
	if got := r.signIn(gitHub, ann); got.Kind != outcomeSignedIn {
		t.Fatalf("a comma-separated full grant gave %+v", got)
	}
	row, err := r.heldRow(gitHub, ann)
	if err != nil || !slices.Equal(row.Scopes, []string{repoScope, readUser}) {
		t.Fatalf("the stored scopes are %q %v", row.Scopes, err)
	}
}

func TestAC22APartialGitHubGrantIsRefusedAndAPackageWithoutTheOptInKeepsItsSpaceReading(t *testing.T) {
	r := gitHubRig(t)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Granted = []string{readUser} })
	if got := r.signIn(gitHub, ann); got.Kind != outcomeMissing || !slices.Equal(got.Missing, []string{repoScope}) {
		t.Fatalf("a partial grant gave %+v", got)
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Granted = nil })
	if got := r.signIn(drive, bob); got.Kind != outcomeMissing {
		t.Fatalf("a comma answer read with the space reading gave %+v", got)
	}
}

func TestAC22WithdrawingAGitHubSignInDeletesItsGrantOnceWithClientBasicAuthAndTheTokenInTheBody(t *testing.T) {
	r := gitHubRig(t)
	access := r.signedIn(gitHub, ann)
	done, err := r.s.Withdraw(context.Background(), gitHub, tenant, ann, "owner")
	if err != nil || !done.Found || done.Revoke != RevokeDone {
		t.Fatalf("the withdrawal gave %+v %v", done, err)
	}
	if got := r.o.Revoked(); !slices.Equal(got, []string{access}) {
		t.Fatalf("the revoke carried %d tokens, want the access token once", len(got))
	}
	reached := r.o.Reached()
	want := "DELETE /applications/client-id/grant application/json client-id"
	if len(reached) == 0 || reached[len(reached)-1] != want {
		t.Fatalf("the revoke reached %q", reached)
	}
	if _, err := r.heldRow(gitHub, ann); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the sign-in is still stored: %v", err)
	}
}

func TestAC22AGitHubRevokeThatIsRefusedOrDownStillClearsTheSignIn(t *testing.T) {
	r := gitHubRig(t)
	r.signedIn(gitHub, ann)
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	done, err := r.s.Withdraw(context.Background(), gitHub, tenant, ann, "owner")
	if err != nil || done.Revoke != RevokeUnreachable {
		t.Fatalf("a revoke GitHub could not take gave %+v %v", done, err)
	}
	r.o.Set(func(s *vendortest.OAuthScript) { s.Down = false })
	r.signedIn(gitHub, bob)
	id := r.s.clientID(gitHub)
	r.s.cfg.Env = func(string) string { return id }
	done, err = r.s.Withdraw(context.Background(), gitHub, tenant, bob, "owner")
	if err != nil || done.Revoke != RevokeUnreachable || !strings.Contains(revokeLine(done.Revoke), "settings") {
		t.Fatalf("a revoke with a wrong client secret gave %+v %v", done, err)
	}
	if _, err := r.heldRow(gitHub, bob); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the sign-in is still stored: %v", err)
	}
}
