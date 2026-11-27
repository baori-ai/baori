package widening

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// removeLimitsFixture is the fixture packages/signer builds its remove-limits change from: the previous policy as
// signed and the next policy removePlanLimits gives, both as exact JSON text.
const removeLimitsFixture = "../../../../packages/signer/test/fixtures/remove-limits.json"

// removeLimits reads the fixture's previous and next policies as the server holds them: signed payloads and decoded.
func removeLimits(t *testing.T) (chain.Signed, chain.Signed, contract.TrustPolicy, contract.TrustPolicy) {
	t.Helper()
	raw, err := os.ReadFile(filepath.FromSlash(removeLimitsFixture))
	if err != nil {
		t.Fatalf("reading the remove-limits fixture: %v", err)
	}
	var fixture struct {
		Previous string `json:"previous_policy"`
		Digest   string `json:"previous_digest"`
		Next     string `json:"next_policy"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	previous := chain.Signed{Digest: chain.DigestOf([]byte(fixture.Previous)), Payload: []byte(fixture.Previous)}
	next := chain.Signed{Digest: chain.DigestOf([]byte(fixture.Next)), Payload: []byte(fixture.Next)}
	if previous.Digest != fixture.Digest {
		t.Fatalf("got the previous digest %s, want the fixture's %s", previous.Digest, fixture.Digest)
	}
	var before, after contract.TrustPolicy
	if json.Unmarshal(previous.Payload, &before) != nil || json.Unmarshal(next.Payload, &after) != nil {
		t.Fatal("the fixture policies do not read")
	}
	return previous, next, before, after
}

// limitsWidening is what Of reads from the fixture's change: a widening that raises the plan limits alone.
func limitsWidening(t *testing.T, before, after contract.TrustPolicy) seams.Widening {
	t.Helper()
	if before.Limits == nil || after.Limits != nil {
		t.Fatalf("got limits %+v then %+v, want the fixture to drop them", before.Limits, after.Limits)
	}
	w, widens, err := Of(context.Background(), before, after, nil)
	if err != nil || !widens || !w.LimitsRaised || w.PeopleAdded != 0 || len(w.DomainsAdded) != 0 {
		t.Fatalf("got %+v, %v, %v, want a widening that raises the limits alone", w, widens, err)
	}
	return w
}

// limitsRig holds the fixture's next policy as the waiting widening over its previous policy in force.
func limitsRig(t *testing.T, previous, next chain.Signed, w seams.Widening) *rig {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.Signed, w.Digest = next, next.Digest
	if err := store.Hold(context.Background(), w); err != nil {
		t.Fatal(err)
	}
	c := &clock{now: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	r := &rig{
		t: t, store: store, policies: &policies{current: previous}, waiting: w,
		passkeys: &seams.FakePasskeyVerifier{Now: c.Now, Credentials: map[string]string{"c0ffee": personA}},
	}
	r.h = NewHandler(Options{
		Widenings: store, Passkeys: r.passkeys, Policies: r.policies, Now: c.Now,
		Limiter: &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: c},
		Apply:   func(_ context.Context, s chain.Signed) error { r.applied = append(r.applied, s); return nil },
	})
	return r
}

// @obligation EF-13S
// @obligation AC-20
// TestEF13SDroppingThePlanLimitsIsAWideningConfirmedOnThePage proves the server reads the policy removePlanLimits
// gives, from the same fixture bytes, as a widening from its contents alone, holds it with the policy in force
// unchanged, shows "Plan limits raised: yes" and the before and after, keeps the limits when the person leaves it
// pending, and puts exactly those bytes in force only after the passkey confirmation on the widening page, which
// refuses framing and ends on the done page (EF-10).
func TestEF13SDroppingThePlanLimitsIsAWideningConfirmedOnThePage(t *testing.T) {
	previous, next, before, after := removeLimits(t)
	r := limitsRig(t, previous, next, limitsWidening(t, before, after))
	path := "/_baori/v1/widening/" + next.Digest
	page := r.get(path)
	wantPage(t, page, http.StatusOK, "Plan limits raised: yes", "People added: 0")
	if page.Header().Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(page.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("got %v, want the widening page refusing framing", page.Header())
	}
	wantPage(t, r.post(path+"/show", r.answered(seams.PurposeShow, next.Digest, next.Digest)), http.StatusOK,
		"Most environments: ", " before, no limit after.")
	wantPage(t, r.get(path+"?left=pending"), http.StatusOK, "Nothing changed.")
	if held, ok, _ := r.store.Waiting(context.Background()); !ok || held.Digest != next.Digest || len(r.applied) != 0 {
		t.Fatal("got the limits dropped, or the change gone, before a person confirmed")
	}
	wantPage(t, r.post(path, r.answered(seams.PurposeWidening, next.Digest, next.Digest)), http.StatusOK,
		"The wider trust policy is in force on this server now.", pages.DoneSentence, pages.DoneScript)
	if len(r.applied) != 1 || string(r.applied[0].Payload) != string(next.Payload) {
		t.Fatalf("got %d applied, want the fixture's next policy once", len(r.applied))
	}
}
