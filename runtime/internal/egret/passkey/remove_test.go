package passkey

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

// confirm answers a fresh Go live challenge with an authenticator.
func (r *rig) confirm(a *authenticator) (string, error) {
	r.t.Helper()
	return r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA)))
}

// TestAC14ANewCodeEnrolsAfterThePasskeyFileIsDeleted proves that deleting passkeys/<PERSON ID>.json, with no restart,
// lets a new code add a new passkey that confirms, also when the old one had counted further, and that the old one
// confirms no more.
func TestAC14ANewCodeEnrolsAfterThePasskeyFileIsDeleted(t *testing.T) {
	r := newRig(t)
	h := r.handler()
	old := r.enrol(personA)
	old.counter = 40
	if _, err := r.confirm(old); err != nil {
		t.Fatalf("got %v, want the old passkey to confirm first", err)
	}
	if err := os.Remove(filepath.Join(r.dir, "passkeys", personA+".json")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.confirm(old); !seamstest.IsCode(err, chain.CodePasskeyNotRegistered) {
		t.Fatalf("got %v, want the removed passkey refused", err)
	}
	code := r.issue(personA)
	fresh := newAuthenticator(t)
	if added := postEnrol(h, code, fresh.register(enrolChallenge(t, h, code))); added.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want the new passkey added", added.Code, added.Body)
	}
	if person, err := r.confirm(fresh); err != nil || person != personA {
		t.Fatalf("got %q, %v, want the new passkey to confirm", person, err)
	}
}
