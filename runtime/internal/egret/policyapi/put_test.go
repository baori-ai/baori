package policyapi

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// routeFixture is a server holding a current policy signed by its two keys, and the policy route over it.
type routeFixture struct {
	store   *memoryStore
	first   testKey
	second  testKey
	current chain.Signed
	audit   *bytes.Buffer
	handler http.Handler
}

func newRouteFixture(t *testing.T, sequence int64, accept Accept) *routeFixture {
	t.Helper()
	f := &routeFixture{store: &memoryStore{}, first: newTestKey(t), second: newTestKey(t), audit: &bytes.Buffer{}}
	f.current = signedPolicy(t, policyOfKeys(sequence, "", f.first, f.second), f.first)
	f.store.history = []chain.Signed{f.current}
	clock := fixedClock{now: testNow()}
	opts := Options{Store: f.store, Accept: accept, Clock: clock, Audit: &chain.AuditLog{W: f.audit}}
	limiter := chain.NewLimiter(clock)
	limiter.PerMinute = 1000
	f.handler = Route(opts, limiter)
	return f
}

// next is the policy continuing the current one, signed by the given keys.
func (f *routeFixture) next(t *testing.T, sequence int64, keys ...testKey) chain.Signed {
	t.Helper()
	return signedPolicy(t, policyOfKeys(sequence, f.current.Digest, f.first, f.second), keys...)
}

func (f *routeFixture) send(offered chain.Signed) int {
	return put(f.handler, offered.Digest, dsse.BundleMediaType, offered.Bundle).Code
}

func (f *routeFixture) unchanged(t *testing.T) {
	t.Helper()
	history, _ := f.store.History()
	if len(history) != 1 || !bytes.Equal(history[0].Payload, f.current.Payload) {
		t.Fatalf("the policy history changed: %d policies", len(history))
	}
}

func acceptAll(chain.Signed, chain.Signed, time.Time) error { return nil }

// TestOutsideSignerRefusedBeforeStore proves a policy bundle signed by a key outside the current policy is refused 403
// signer-not-trusted before anything is stored or the chain verifier runs.
//
// @obligation AC-5
func TestOutsideSignerRefusedBeforeStore(t *testing.T) {
	verified := false
	f := newRouteFixture(t, 1, func(chain.Signed, chain.Signed, time.Time) error { verified = true; return nil })
	outsider := newTestKey(t)
	answer := put(f.handler, f.next(t, 2, outsider).Digest, dsse.BundleMediaType, f.next(t, 2, outsider).Bundle)
	if answer.Code != http.StatusForbidden {
		t.Fatalf("an outside signer answered %d, want 403", answer.Code)
	}
	if code, sentence, _ := refusalOf(t, answer); code != CodeSignerNotTrusted || sentence == "" {
		t.Fatalf("an outside signer was refused with %q", code)
	}
	if verified {
		t.Fatalf("the chain verifier ran before the signers were checked")
	}
	f.unchanged(t)
}

// TestDigestAndRepeat proves a bundle whose payload digest differs from the path is refused 400 digest-mismatch with
// nothing stored, and an accepted policy sent again answers 200 and changes nothing.
//
// @obligation AC-46
func TestDigestAndRepeat(t *testing.T) {
	f := newRouteFixture(t, 1, acceptAll)
	offered := f.next(t, 2, f.first)
	other := f.next(t, 3, f.first)
	mismatch := put(f.handler, other.Digest, dsse.BundleMediaType, offered.Bundle)
	if code, _, _ := refusalOf(t, mismatch); mismatch.Code != http.StatusBadRequest || code != CodeDigestMismatch {
		t.Fatalf("a digest mismatch answered %d %q", mismatch.Code, code)
	}
	f.unchanged(t)
	if status := f.send(offered); status != http.StatusCreated {
		t.Fatalf("the next policy answered %d, want 201", status)
	}
	if status := f.send(offered); status != http.StatusOK {
		t.Fatalf("the same policy again answered %d, want 200", status)
	}
	if status := f.send(f.current); status != http.StatusOK {
		t.Fatalf("an earlier accepted policy answered %d, want 200", status)
	}
	if history, _ := f.store.History(); len(history) != 2 {
		t.Fatalf("a repeated policy was stored again: %d policies", len(history))
	}
}

// TestNoRollbackNoFork proves a policy with the current sequence and another digest, and one with a lower sequence,
// are each refused 409 chain-refused with policy-sequence-skipped, and the current policy stays in force.
//
// @obligation AC-47
func TestNoRollbackNoFork(t *testing.T) {
	f := newRouteFixture(t, 4, acceptAll)
	for _, sequence := range []int64{4, 3} {
		answer := put(f.handler, f.next(t, sequence, f.first).Digest, dsse.BundleMediaType,
			f.next(t, sequence, f.first).Bundle)
		code, sentence, chainCode := refusalOf(t, answer)
		if answer.Code != http.StatusConflict || code != chain.CodeChainRefused || chainCode != codeSequenceSkipped {
			t.Fatalf("sequence %d answered %d %q %q", sequence, answer.Code, code, chainCode)
		}
		if sentence != chain.Sentence(codeSequenceSkipped) {
			t.Fatalf("sequence %d has the sentence %q", sequence, sentence)
		}
	}
	f.unchanged(t)
}

// TestChainCodeIsAnswered proves a C10 refusal of the chain verifier answers 409 with its code and nothing is stored,
// and a policy it accepts answers 201 and becomes current, with an audit record for each.
func TestChainCodeIsAnswered(t *testing.T) {
	refuse := func(chain.Signed, chain.Signed, time.Time) error {
		return chain.Refuse("policy-widening-one-signature")
	}
	f := newRouteFixture(t, 1, refuse)
	answer := put(f.handler, f.next(t, 2, f.first).Digest, dsse.BundleMediaType, f.next(t, 2, f.first).Bundle)
	if _, _, chainCode := refusalOf(t, answer); chainCode != "policy-widening-one-signature" {
		t.Fatalf("the chain code was not carried: %q", chainCode)
	}
	f.unchanged(t)
	g := newRouteFixture(t, 1, acceptAll)
	offered := g.next(t, 2, g.first, g.second)
	if status := g.send(offered); status != http.StatusCreated {
		t.Fatalf("the next policy answered %d", status)
	}
	current, _, _ := g.store.Current()
	if current.Digest != offered.Digest || !slices.Equal(current.Signers, []string{g.first.id, g.second.id}) {
		t.Fatalf("the stored policy is not the offered one with both signers: %v", current.Signers)
	}
	for _, want := range []string{chain.EventPolicyAccepted, g.first.id, offered.Digest} {
		if !strings.Contains(g.audit.String(), want) {
			t.Fatalf("the audit log lacks %q", want)
		}
	}
	if !strings.Contains(f.audit.String(), chain.EventPolicyRefused) {
		t.Fatalf("the refusal was not audited")
	}
}
