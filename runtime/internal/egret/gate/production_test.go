package gate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// promote admits a staged release to production: staged by the test key, co-signed by b, approved by c.
func (w *world) promote(payload []byte, s statement) error {
	w.t.Helper()
	return w.admit(payload, imageA, w.approval(s, w.ring.c), w.ring.test, w.ring.b)
}

func digestOf(payload []byte) string {
	return chain.DigestOf(payload)
}

// @obligation AC-31
// TestProductionRefusalsAndTrain proves AC-31: an approval statement replayed with an equal sequence, one older than
// approval_expires_after_days by the connector's own clock and a production release with no co-signature are refused
// with approval-replayed, approval-expired and production-no-cosignature and counted under the approval class, and a
// train of three digests applies its releases in the listed order only.
func TestProductionRefusalsAndTrain(t *testing.T) {
	w := newWorld(t, Production, nil)
	for _, step := range trainSteps(w) {
		wantCode(t, step.name, step.err(), step.want)
		wantClass(t, step.name, step.want, chain.ClassApproval)
	}
	if got := w.ledger.load().Production; got.Sequence != 6 || got.Next != 1 {
		t.Fatalf("got the train %+v, want sequence 6 at its first release", got)
	}
}

type trainStep struct {
	name string
	err  func() error
	want string
}

func trainSteps(w *world) []trainStep {
	one, two, three := w.release(rel{sequence: 1}), w.release(rel{sequence: 2}), w.release(rel{sequence: 3})
	train := []string{digestOf(one), digestOf(two), digestOf(three)}
	promote := func(payload []byte, s statement) func() error { return func() error { return w.promote(payload, s) } }
	single := func(sequence int64, issued string) statement {
		return statement{sequence: sequence, issued: issued, releases: train[:1]}
	}
	alone := func(signer testKey) func() error {
		return func() error { return w.admit(one, imageA, w.approval(single(6, ""), w.ring.c), signer) }
	}
	first := statement{sequence: 5, releases: train}
	return []trainStep{
		{"the first release out of order", promote(two, first), CodeBinding},
		{"the train's first release", promote(one, first), admitted},
		{"the train's first release again", promote(one, first), admitted},
		{"skipping the second release", promote(three, first), CodeBinding},
		{"the train's second release", promote(two, first), admitted},
		{"the train's first release after the second", promote(one, first), CodeReplayed},
		{"the train's third release", promote(three, first), admitted},
		{"another statement at the same sequence", promote(one, single(5, earlier)), CodeReplayed},
		{"a lower sequence", promote(one, single(4, "")), CodeReplayed},
		{"a statement older than seven days", promote(one, single(6, "2026-08-25T09:59:59Z")), CodeExpired},
		{"a statement dated ahead of the clock", promote(one, single(6, "2026-09-01T10:05:01Z")), CodeExpired},
		{"no co-signature", alone(w.ring.test), CodeNoCosignature},
		{"the staging signer co-signing alone", alone(w.ring.a), CodeNoCosignature},
		{"a rollback exactly seven days old", promote(one, single(6, "2026-08-25T10:00:00Z")), admitted},
	}
}

func wantClass(t *testing.T, name, code, class string) {
	t.Helper()
	if code != admitted && apply.ClassOf(code) != class {
		t.Fatalf("%s: counted under %s, want %s", name, apply.ClassOf(code), class)
	}
}

// removeC appends a policy that drops c's key and adds another strict presence key for the same person.
func (w *world) removeC() {
	next := w.policy
	next.Sequence, next.Keys = 2, []contract.TrustPolicyKeysItem{
		w.ring.a.entry, w.ring.b.entry, w.ring.test.entry,
		newKey(w.t, "laptop-d", personC, true, chain.ScopeTest, chain.ScopeStrict).entry,
	}
	w.store.history = append(w.store.history, signedPolicy(w.t, next))
}

// @obligation AC-53
// TestStatementBinding proves AC-53: approval statements bound to another application, another environment and
// another policy digest, or naming another release, are refused with approval-binding, and statements signed by a key
// removed from the current policy, by a test key or not at all with approval-signer-outside; each is counted.
func TestStatementBinding(t *testing.T) {
	w := newWorld(t, Production, nil)
	w.removeC()
	payload := w.release(rel{})
	release := []string{digestOf(payload)}
	cases := map[string]struct {
		approval []byte
		want     string
	}{
		"another application": {w.approval(statement{
			sequence: 1, application: "P-01M8C0000000000000000000C0",
			releases: release,
		}, w.ring.a), CodeBinding},
		"another environment": {w.approval(statement{sequence: 1, environment: "production-eu", releases: release},
			w.ring.a), CodeBinding},
		"another policy digest": {w.approval(statement{
			sequence: 1, policy: w.store.history[0].Digest,
			releases: release,
		}, w.ring.a), CodeBinding},
		"another release": {w.approval(statement{sequence: 1, releases: []string{"sha256:" + sixtyFour("7c")}},
			w.ring.a), CodeBinding},
		"not a statement": {bundleOf(t, "application/vnd.baori.approval-statement.v1+json", []byte(`{"a":1}`),
			w.ring.a), CodeBinding},
		"a key removed from the policy": {
			w.approval(statement{sequence: 1, releases: release}, w.ring.c),
			CodeSignerOutside,
		},
		"a test key":   {w.approval(statement{sequence: 1, releases: release}, w.ring.test), CodeSignerOutside},
		"no statement": {nil, CodeSignerOutside},
	}
	for name, c := range cases {
		wantCode(t, name, w.admit(payload, imageA, c.approval, w.ring.test, w.ring.b), c.want)
		wantClass(t, name, c.want, chain.ClassApproval)
	}
}

// @obligation AC-31
// TestProductionNeedsPresenceKeysAndNoHold proves production refuses with production-presence-keys-short while the
// policy holds fewer strict presence keys than min_presence_keys, and with production-break-glass-hold inside the
// 72 hours after break glass, while staging never asks for the hold.
func TestProductionNeedsPresenceKeysAndNoHold(t *testing.T) {
	short := newWorld(t, Production, func(p *contract.TrustPolicy) { p.Production.MinPresenceKeys = 4 })
	payload := short.release(rel{})
	wantCode(t, "three presence keys of four", short.promote(payload, statement{
		sequence: 1,
		releases: []string{digestOf(payload)},
	}), CodePresenceKeysShort)
	held := newWorld(t, Production, nil)
	held.hold = chain.Refuse(CodeBreakGlassHold)
	wantCode(t, "inside the hold", held.promote(held.release(rel{}), statement{sequence: 1}), CodeBreakGlassHold)
	stagingHeld := newWorld(t, staging, nil)
	stagingHeld.hold = chain.Refuse(CodeBreakGlassHold)
	wantCode(t, "staging inside the hold", stagingHeld.admit(stagingHeld.release(rel{}), imageA, nil,
		stagingHeld.ring.a), admitted)
}

// @obligation AC-63
// TestApprovalAndRefusalAudit proves the gate audits an accepted approval statement with its key id, person and
// digest, and a refused approval and a refused release with their codes, and that no record holds key material.
func TestApprovalAndRefusalAudit(t *testing.T) {
	w := newWorld(t, Production, nil)
	w.now = w.now.Add(time.Minute)
	payload := w.release(rel{})
	wantCode(t, "approved", w.promote(payload, statement{sequence: 1, releases: []string{digestOf(payload)}}),
		admitted)
	wantCode(t, "replayed", w.promote(payload, statement{
		sequence: 1, issued: earlier,
		releases: []string{digestOf(payload)},
	}), CodeReplayed)
	want := []chain.AuditRecord{
		{Event: chain.EventApprovalAccepted, KeyID: string(w.ring.c.entry.KeyID), Person: personC},
		{Event: chain.EventApprovalRefused, Code: CodeReplayed},
		{Event: chain.EventReleaseRefused, Code: CodeReplayed, Digest: digestOf(payload)},
	}
	records := auditLines(t, w.audit)
	if len(records) != len(want) || records[0].Digest == "" {
		t.Fatalf("got %+v, want %+v", records, want)
	}
	for index, record := range records {
		record.At = time.Time{}
		if index == 0 {
			record.Digest = ""
		}
		if record != want[index] {
			t.Fatalf("record %d: got %+v, want %+v", index, record, want[index])
		}
	}
	if strings.Contains(w.audit.String(), w.ring.c.entry.PublicKey[:24]) {
		t.Fatal("an audit record holds key material")
	}
}

// junkFirst is a release bundle whose first signature claims a key id with no signature that verifies, followed by
// the real signatures of the signers.
func (w *world) junkFirst(payload []byte, signers ...testKey) []byte {
	w.t.Helper()
	var parsed struct {
		Envelope dsse.Envelope `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(bundleOf(w.t, dsse.PayloadTypeRelease, payload, signers...), &parsed); err != nil {
		w.t.Fatal(err)
	}
	junk := dsse.Signature{KeyID: "sha256:" + sixtyFour("0f"), Sig: "AAAA"}
	parsed.Envelope.Signatures = append([]dsse.Signature{junk}, parsed.Envelope.Signatures...)
	raw, err := json.Marshal(map[string]any{mediaField: dsse.BundleMediaType, envelopeField: parsed.Envelope})
	if err != nil {
		w.t.Fatal(err)
	}
	return raw
}

// @obligation AC-31
// @obligation AC-32
// TestStagingSignerMustHaveVerified proves the staging signer is the first signature that verified under the policy,
// never a key id the envelope only claims: one presence key behind a junk first signature has no co-signature, and
// with the two-person rule on a co-signer of the staging signer's own person is no co-signature either, while with
// the rule off one person may stage with a test key and co-sign with a presence key.
func TestStagingSignerMustHaveVerified(t *testing.T) {
	a2 := newKey(t, "laptop-a2", personA, true, chain.ScopeTest, chain.ScopeStrict)
	alsoA := func(p *contract.TrustPolicy) {
		p.Production.TwoPersonRule = true
		p.Keys = append(p.Keys, a2.entry)
	}
	cases := []struct {
		name   string
		change func(*contract.TrustPolicy)
		bundle func(w *world, payload []byte) []byte
		want   string
	}{
		{"one presence key behind a junk first signature", twoPersonOn, func(w *world, payload []byte) []byte {
			return w.junkFirst(payload, w.ring.b)
		}, CodeNoCosignature},
		{"a co-signer of the staging signer's person", alsoA, func(w *world, payload []byte) []byte {
			return bundleOf(w.t, dsse.PayloadTypeRelease, payload, w.ring.test, a2)
		}, CodeNoCosignature},
		{"one person with the rule off", nil, func(w *world, payload []byte) []byte {
			return bundleOf(w.t, dsse.PayloadTypeRelease, payload, w.ring.test, w.ring.a)
		}, admitted},
	}
	for _, c := range cases {
		w := newWorld(t, Production, c.change)
		payload := w.release(rel{authors: authors(0)})
		bundle := c.bundle(w, payload)
		approval := w.approval(statement{sequence: 1, releases: []string{digestOf(payload)}}, w.ring.b)
		err := w.gate.Admit(t.Context(), desiredOf(Production, payload, bundle, imageA), bundle, approval)
		wantCode(t, c.name, err, c.want)
	}
}

// @obligation AC-31
// TestHoldAndApprovalRefusalsArePassing proves a break glass hold, a missing approval statement and an approval by
// the wrong person are refusals the gate marks Passing, so the same desired state is tried again on the next sync,
// while a release with no co-signature is a lasting refusal.
func TestHoldAndApprovalRefusalsArePassing(t *testing.T) {
	held := newWorld(t, Production, nil)
	held.hold = chain.Refuse(CodeBreakGlassHold)
	payload := held.release(rel{})
	wantPassing(t, "a hold", held.promote(payload, statement{sequence: 1}), true)
	missing := newWorld(t, Production, nil)
	wantPassing(t, "no approval yet", missing.admit(missing.release(rel{}), imageA, nil, missing.ring.test,
		missing.ring.b), true)
	same := newWorld(t, Production, twoPersonOn)
	samePayload := same.release(rel{authors: authors(0)})
	approval := same.approval(statement{sequence: 1, releases: []string{digestOf(samePayload)}}, same.ring.a)
	wantPassing(t, "the staging signer's person approves", same.admit(samePayload, imageA, approval, same.ring.test,
		same.ring.b), true)
	alone := newWorld(t, Production, nil)
	wantPassing(t, "no co-signature", alone.admit(alone.release(rel{}), imageA, nil, alone.ring.test), false)
}

func wantPassing(t *testing.T, name string, err error, want bool) {
	t.Helper()
	var mark interface{ Passing() bool }
	if got := errors.As(err, &mark) && mark.Passing(); got != want || codeOf(err) == "" {
		t.Fatalf("%s: got %v passing %v, want a refusal passing %v", name, err, got, want)
	}
}

// @obligation AC-36
// TestExpiredPolicyRefusesProductionOnly proves a production release under a policy past its expires_at by the
// server's clock is refused with production-policy-expired, while a staging release at the same time is admitted.
func TestExpiredPolicyRefusesProductionOnly(t *testing.T) {
	production := newWorld(t, Production, nil)
	production.now = at(t, string(production.policy.ExpiresAt))
	payload := production.release(rel{})
	wantCode(t, "production after expiry", production.promote(payload, statement{
		sequence: 1, issued: string(production.policy.ExpiresAt), releases: []string{digestOf(payload)},
	}), CodePolicyExpired)
	staged := newWorld(t, staging, nil)
	staged.now = at(t, string(staged.policy.ExpiresAt))
	wantCode(t, "staging after expiry", staged.admit(staged.release(rel{}), imageA, nil, staged.ring.a), admitted)
}

// @obligation AC-6
// TestCoSignerPersonComparesWithoutCase proves the co-signature check with the two-person rule on compares person
// ids without case: a co-signer key whose person is the staging signer's in lower case is production-no-cosignature.
func TestCoSignerPersonComparesWithoutCase(t *testing.T) {
	ring := newRing(t)
	current := basePolicy(ring)
	current.Production.TwoPersonRule = true
	lower := ring.b
	lower.entry.Person = strings.ToLower(personA)
	current.Keys = []contract.TrustPolicyKeysItem{ring.a.entry, lower.entry}
	bundle := bundleOf(t, dsse.PayloadTypeRelease, []byte(`{}`), ring.a, lower)
	err := cosigned(cosign{
		rel: releaseDoc{bundle: bundle}, current: policy.Current{Policy: current}, stager: string(ring.a.entry.KeyID),
		person: personA,
	})
	wantCode(t, "a co-signer of the same person in lower case", err, CodeNoCosignature)
}

// @obligation UE-21
// TestUE21APausedKeyIsRefusedForProductionAtOnce proves a key listed as paused while its removal waits is refused for
// production with key-paused-removal whether it staged, co-signed or approved, and the same release passes with no
// paused key or another one.
func TestUE21APausedKeyIsRefusedForProductionAtOnce(t *testing.T) {
	for name, pick := range map[string]func(keyRing) testKey{
		"the co-signer": func(r keyRing) testKey { return r.b }, "the approver": func(r keyRing) testKey { return r.c },
		"the stager": func(r keyRing) testKey { return r.test }, "another key": func(r keyRing) testKey { return r.outside },
		"no key": func(keyRing) testKey { return testKey{} },
	} {
		w := newWorld(t, Production, nil)
		opts := w.gate.opts
		var listed []seams.PausedKey
		if key := pick(w.ring); key.entry.KeyID != "" {
			listed = []seams.PausedKey{{KeyID: string(key.entry.KeyID), FinalAt: w.now.Add(time.Hour)}}
		}
		opts.Paused = &seams.FakePausedKeys{Keys: listed}
		gate, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		w.gate = gate
		one := w.release(rel{sequence: 1})
		want := chain.CodeKeyPausedRemoval
		if name == "another key" || name == "no key" {
			want = admitted
		}
		wantCode(t, name, w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}}), want)
	}
}

// @obligation UE-21
// TestUE21ThePausedKeysSeamMayFail proves a seam that cannot answer stops production with its own error.
func TestUE21ThePausedKeysSeamMayFail(t *testing.T) {
	g := &Gate{opts: Options{Paused: failingPaused{}}}
	if err := g.PausedFromProduction(context.Background(), []string{"k"}); err == nil {
		t.Fatal("got production admitted though the pause list could not be read")
	}
	if err := (&Gate{}).PausedFromProduction(context.Background(), []string{"k"}); err != nil {
		t.Fatalf("got %v, want a gate with no pause list to check nothing", err)
	}
}

type failingPaused struct{}

func (failingPaused) Paused(context.Context) ([]seams.PausedKey, error) {
	return nil, errors.New("cannot read")
}

// @obligation UE-21
// TestUE21KindOfNamesWhoSigned proves a presence key is a person, a key without presence the test key, a CI identity
// CI, and a key the policy does not list no kind.
func TestUE21KindOfNamesWhoSigned(t *testing.T) {
	w := newWorld(t, Production, nil)
	id := func(k testKey) []string { return []string{string(k.entry.KeyID)} }
	for name, c := range map[string]struct {
		keys []string
		ci   bool
		want seams.SignerKind
	}{
		"a person":     {id(w.ring.a), false, seams.SignerPerson},
		"the test key": {id(w.ring.test), false, seams.SignerTestKey},
		"ci":           {nil, true, seams.SignerCI},
		"unknown":      {[]string{"sha256:none"}, false, ""},
		"both of them": {append(id(w.ring.test), id(w.ring.b)...), false, seams.SignerPerson},
	} {
		if got := KindOf(w.policy, c.keys, c.ci); got != c.want {
			t.Fatalf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
