package policyapi

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/widening"
)

const wideningPerson = "01J8A2B3C4D5E6F7G8H9J0K1M2"

// wideningFixture is a policy route that holds widenings, and the widening page over the same store.
type wideningFixture struct {
	*routeFixture
	widenings *widening.Store
	passkeys  *seams.FakePasskeyVerifier
	page      http.Handler
}

func newWideningFixture(t *testing.T) *wideningFixture {
	t.Helper()
	f := &wideningFixture{routeFixture: newRouteFixture(t, 1, acceptAll)}
	store, err := widening.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.widenings = store
	clock := fixedClock{now: testNow()}
	opts := Options{Store: f.store, Accept: acceptAll, Clock: clock, Widenings: store}
	limiter := chain.NewLimiter(clock)
	limiter.PerMinute = 1000
	f.handler = Route(opts, limiter)
	f.passkeys = &seams.FakePasskeyVerifier{Now: clock.Now, Credentials: map[string]string{"c0ffee": wideningPerson}}
	f.page = widening.NewHandler(widening.Options{
		Widenings: store, Passkeys: f.passkeys, Policies: f.store, Apply: Apply(opts), Now: clock.Now,
		Limiter: limiter,
	})
	return f
}

// widened is the next policy with one more domain on staging, signed by the first key.
func (f *wideningFixture) widened(t *testing.T, domain string) chain.Signed {
	t.Helper()
	policy := policyOfKeys(2, f.current.Digest, f.first, f.second)
	environment := policy.Environments[stagingName]
	environment.Reach.Domains = append(environment.Reach.Domains, domain)
	policy.Environments[stagingName] = environment
	return signedPolicy(t, policy, f.first)
}

// confirm posts the widening page's confirmation of a digest with a passkey bound to binding.
func (f *wideningFixture) confirm(t *testing.T, digest, binding string) *httptest.ResponseRecorder {
	t.Helper()
	c, _ := f.passkeys.Challenge(context.Background(), seams.PurposeWidening, binding)
	id, _ := hex.DecodeString("c0ffee")
	enc := base64.RawURLEncoding.EncodeToString
	form := url.Values{
		passkey.FieldDigest: {digest}, passkey.FieldChallenge: {c.ID}, passkey.FieldCredential: {enc(id)},
		passkey.FieldClientData: {enc([]byte("{}"))}, passkey.FieldAuthenticatorData: {enc([]byte("d"))},
		passkey.FieldSignature: {enc(c.Bytes)},
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/_baori/v1/widening/"+digest,
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answer := httptest.NewRecorder()
	f.page.ServeHTTP(answer, req)
	return answer
}

// @obligation UE-26
// TestUE26AWideningPolicyWaitsForAPasskeyConfirmation proves AC-37: a policy adding a domain is held with 202 and the
// widening page in Location while the old policy stays in force, and takes effect once a person confirms it with
// the server passkey on the widening page.
func TestUE26AWideningPolicyWaitsForAPasskeyConfirmation(t *testing.T) {
	f := newWideningFixture(t)
	next := f.widened(t, "partner.example.test")
	answer := put(f.handler, next.Digest, dsse.BundleMediaType, next.Bundle)
	if answer.Code != http.StatusAccepted || answer.Header().Get("Location") != WideningPage(next.Digest) {
		t.Fatalf("got %d %q, want 202 and the widening page", answer.Code, answer.Header().Get("Location"))
	}
	f.unchanged(t)
	waiting, ok, _ := f.widenings.Waiting(context.Background())
	if !ok || waiting.Digest != next.Digest || len(waiting.DomainsAdded) != 1 ||
		waiting.PreviousDigest != f.current.Digest {
		t.Fatalf("got %+v, want the widening held", waiting)
	}
	confirmed := f.confirm(t, next.Digest, next.Digest)
	if confirmed.Code != http.StatusOK || !strings.Contains(confirmed.Body.String(), "in force on this server now") {
		t.Fatalf("got %d %s, want the change confirmed", confirmed.Code, confirmed.Body)
	}
	if current, _, _ := f.store.Current(); current.Digest != next.Digest {
		t.Fatalf("got %s in force, want the confirmed widening", current.Digest)
	}
}

// @obligation UE-26
// TestUE26ANewerWideningReplacesTheWaitingOne proves a newer widening replaces the waiting one, confirming the old
// digest is widening-not-waiting, and the old policy stays in force meanwhile.
func TestUE26ANewerWideningReplacesTheWaitingOne(t *testing.T) {
	f := newWideningFixture(t)
	first, second := f.widened(t, "one.example.test"), f.widened(t, "two.example.test")
	for _, offered := range []chain.Signed{first, second} {
		if code := f.send(offered); code != http.StatusAccepted {
			t.Fatalf("got %d, want the widening held", code)
		}
	}
	old := f.confirm(t, first.Digest, first.Digest)
	if old.Code != http.StatusConflict || !strings.Contains(old.Body.String(), `data-code="widening-not-waiting"`) {
		t.Fatalf("got %d %s, want widening-not-waiting", old.Code, old.Body)
	}
	f.unchanged(t)
	if answer := f.confirm(t, second.Digest, second.Digest); answer.Code != http.StatusOK {
		t.Fatalf("got %d, want the latest widening confirmed", answer.Code)
	}
}

// @obligation UE-26
// TestUE26AChangeThatDoesNotWidenTakesEffectAtOnce proves a policy that widens nothing is put in force with 201.
func TestUE26AChangeThatDoesNotWidenTakesEffectAtOnce(t *testing.T) {
	f := newWideningFixture(t)
	next := f.next(t, 2, f.first)
	if code := f.send(next); code != http.StatusCreated {
		t.Fatalf("got %d, want 201", code)
	}
	if _, ok, _ := f.widenings.Waiting(context.Background()); ok {
		t.Fatal("got a change that widens nothing held")
	}
}

// @obligation UE-26
// TestUE26TheFirstPolicyIsExempt proves the first policy is installed and in force at once: it is never held, as
// there is no policy in force for it to widen.
func TestUE26TheFirstPolicyIsExempt(t *testing.T) {
	f := newWideningFixture(t)
	first := f.current
	dir := t.TempDir()
	policyFile, bundleFile := filepath.Join(dir, "policy.json"), filepath.Join(dir, "policy.sigstore.json")
	_ = os.WriteFile(policyFile, first.Payload, 0o600)
	_ = os.WriteFile(bundleFile, first.Bundle, 0o600)
	empty := &memoryStore{}
	install := Install{Store: empty, First: func([]byte) (chain.Signed, error) { return first, nil }}
	if err := install.Run(context.Background(), Files{Policy: policyFile, Bundle: bundleFile}); err != nil {
		t.Fatal(err)
	}
	if current, ok, _ := empty.Current(); !ok || current.Digest != first.Digest {
		t.Fatal("got the first policy not in force")
	}
	if _, ok, _ := f.widenings.Waiting(context.Background()); ok {
		t.Fatal("got the first policy held")
	}
}

// @obligation UE-26
// TestUE26ApplyChecksAgainstThePolicyInForce proves a confirmed widening is checked again when applied: one the chain
// has moved past is refused, one already in force is nil, and a server with no policy refuses.
func TestUE26ApplyChecksAgainstThePolicyInForce(t *testing.T) {
	f := newWideningFixture(t)
	opts := Options{Store: f.store, Accept: acceptAll, Clock: fixedClock{now: testNow()}}
	held := f.widened(t, "one.example.test")
	if code := f.send(f.next(t, 2, f.first)); code != http.StatusCreated {
		t.Fatalf("got %d, want a narrowing change in force", code)
	}
	if err := Apply(opts)(context.Background(), held); err == nil {
		t.Fatal("got a widening applied over a policy that moved past it")
	}
	current, _, _ := f.store.Current()
	if err := Apply(opts)(context.Background(), current); err != nil {
		t.Fatalf("got %v applying the policy in force, want nil", err)
	}
	empty := Options{Store: &memoryStore{}, Accept: acceptAll, Clock: opts.Clock}
	if err := Apply(empty)(context.Background(), held); err == nil {
		t.Fatal("got a widening applied on a server with no policy")
	}
	refusing := Options{Store: f.store, Accept: refuseAll, Clock: opts.Clock}
	if err := Apply(refusing)(context.Background(), f.widened(t, "x.example.test")); err == nil {
		t.Fatal("got a widening the chain verifier refuses applied")
	}
}
