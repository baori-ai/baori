package gate

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const planFile = "plans/refund.json"

// @obligation AC-30
// TestStagingRefusals proves AC-30: a release signed outside the policy it names, a desired state naming the digest
// for another environment and an image whose re-derived projection differs are refused with release-outside-policy,
// release-wrong-environment and release-projection-differs, each counted under the release class of observed state,
// while a release signed in the policy for this environment is admitted.
func TestStagingRefusals(t *testing.T) {
	cases := map[string]struct {
		run  func(w *world) error
		want string
	}{
		"a test key release for staging is admitted": {func(w *world) error {
			return w.admit(w.release(rel{}), imageA, nil, w.ring.test)
		}, admitted},
		"signed outside the policy": {func(w *world) error {
			return w.admit(w.release(rel{}), imageA, nil, w.ring.outside)
		}, CodeOutsidePolicy},
		"a desired state for another environment": {func(w *world) error {
			payload := w.release(rel{})
			bundle := bundleOf(w.t, dsse.PayloadTypeRelease, payload, w.ring.a)
			return w.gate.Admit(context.Background(), desiredOf(bankSandbox, payload, bundle, imageA), bundle, nil)
		}, CodeWrongEnvironment},
		"a release of another application": {func(w *world) error {
			return w.admit(w.release(rel{project: "P-01M8C0000000000000000000C0"}), imageA, nil, w.ring.a)
		}, CodeWrongEnvironment},
		"a projection that differs from the image": {func(w *world) error {
			w.layout.files[planFile] = []byte(`{"agent":"refund","manifest":{"job":"Refund."},"steps":[]}`)
			return w.admit(w.release(rel{}), imageA, nil, w.ring.a)
		}, CodeProjectionDiffers},
		"an image that is not a target": {func(w *world) error {
			return w.admit(w.release(rel{}), builtImage, nil, w.ring.a)
		}, CodeImageNotTarget},
		"a release naming a policy this server lacks": {func(w *world) error {
			return w.admit(w.release(rel{policy: "sha256:" + sixtyFour("9e")}), imageA, nil, w.ring.a)
		}, CodePolicyUnknown},
	}
	for name, c := range cases {
		w := newWorld(t, staging, nil)
		err := c.run(w)
		wantCode(t, name, err, c.want)
		if c.want != admitted && apply.ClassOf(c.want) != chain.ClassRelease {
			t.Fatalf("%s: counted under %s, want %s", name, apply.ClassOf(c.want), chain.ClassRelease)
		}
	}
}

func pick(name string) func(keyRing) testKey {
	return func(r keyRing) testKey {
		return map[string]testKey{"a": r.a, "test": r.test, "ci": r.ci, "outside": r.outside}[name]
	}
}

func sixtyFour(pair string) string {
	out := ""
	for range 32 {
		out += pair
	}
	return out
}

// @obligation AC-30
// TestDigestsMustMatchTheDesiredState proves the release bundle of the sync reply is the one the desired state names:
// another bundle, no bundle and a payload other than the release digest are refused with release-digest-mismatch.
func TestDigestsMustMatchTheDesiredState(t *testing.T) {
	w := newWorld(t, staging, nil)
	payload := w.release(rel{})
	bundle := bundleOf(t, dsse.PayloadTypeRelease, payload, w.ring.a)
	desired := desiredOf(staging, payload, bundle, imageA)
	other := bundleOf(t, dsse.PayloadTypeRelease, payload, w.ring.b)
	otherPayload := desiredOf(staging, w.release(rel{sequence: 2}), bundle, imageA)
	notABundle := desiredOf(staging, payload, []byte(`{}`), imageA)
	for name, run := range map[string]func() error{
		"another bundle":      func() error { return w.gate.Admit(context.Background(), desired, other, nil) },
		"no bundle":           func() error { return w.gate.Admit(context.Background(), desired, nil, nil) },
		"another payload":     func() error { return w.gate.Admit(context.Background(), otherPayload, bundle, nil) },
		"not a bundle at all": func() error { return w.gate.Admit(context.Background(), notABundle, []byte(`{}`), nil) },
	} {
		wantCode(t, name, run(), CodeDigestMismatch)
	}
}

// @obligation AC-30
// TestScopesAndRoads proves the scope and road rules: a strict environment refuses a test key and a CI identity with
// release-test-key-scope and takes a strict key; releases_from ci refuses a laptop release and laptop a CI release
// with release-road; a CI identity that signs with a key releases to staging.
func TestScopesAndRoads(t *testing.T) {
	roadIs := func(road string) func(*contract.TrustPolicy) {
		return func(p *contract.TrustPolicy) { p.ReleasesFrom = road }
	}
	cases := []struct {
		name        string
		environment string
		change      func(*contract.TrustPolicy)
		signer      func(keyRing) testKey
		want        string
	}{
		{"a test key for a strict environment", bankSandbox, nil, pick("test"), CodeTestKeyScope},
		{"a CI key for a strict environment", bankSandbox, nil, pick("ci"), CodeTestKeyScope},
		{"an outside key for a strict environment", bankSandbox, nil, pick("outside"), CodeOutsidePolicy},
		{"a strict key for a strict environment", bankSandbox, nil, pick("a"), admitted},
		{"a CI key for staging", staging, nil, pick("ci"), admitted},
		{"a laptop release when only CI may release", staging, roadIs(roadCI), pick("a"), CodeRoad},
		{"a CI release when only laptops may release", staging, roadIs(roadLaptop), pick("ci"), CodeRoad},
		{"a CI release when CI may release", staging, roadIs(roadCI), pick("ci"), admitted},
		{"an environment the policy lacks", "qa", nil, pick("a"), CodeWrongEnvironment},
	}
	for _, c := range cases {
		w := newWorld(t, c.environment, c.change)
		wantCode(t, c.name, w.admit(w.release(rel{}), imageA, nil, c.signer(w.ring)), c.want)
	}
}

// @obligation AC-30
// TestOneReleaseChainPerEnvironment proves the release chain of an environment only rises: a lower sequence, or the
// same sequence with other bytes, is release-sequence-older, while the same release again is admitted.
func TestOneReleaseChainPerEnvironment(t *testing.T) {
	w := newWorld(t, staging, nil)
	second := w.release(rel{sequence: 2})
	wantCode(t, "the second release", w.admit(second, imageA, nil, w.ring.a), admitted)
	wantCode(t, "the same release again", w.admit(second, imageA, nil, w.ring.a), admitted)
	wantCode(t, "an older release", w.admit(w.release(rel{sequence: 1}), imageA, nil, w.ring.a), CodeSequenceOlder)
	sameNumber := w.release(rel{sequence: 2, projection: extendedProjection})
	wantCode(t, "other bytes at the same sequence", w.admit(sameNumber, imageA, nil, w.ring.a), CodeSequenceOlder)
	wantCode(t, "the next release", w.admit(w.release(rel{sequence: 3, previous: digestOf(second)}), imageA, nil,
		w.ring.a), admitted)
}

// @obligation AC-30
// TestEarlierPolicyStillSignsItsReleases proves rule 4: a release naming a policy accepted earlier verifies under that
// policy only for the release sequence first admitted under it, a key a later policy removed never counts, any other
// sequence naming the earlier policy is release-outside-policy, and a sequence pinned to the earlier policy cannot be
// admitted again under the newer one.
func TestEarlierPolicyStillSignsItsReleases(t *testing.T) {
	w := newWorld(t, staging, nil)
	first := w.currentDigest()
	pinned := w.release(rel{sequence: 2, policy: first})
	wantCode(t, "a release under the policy in force", w.admit(pinned, imageA, nil, w.ring.a), admitted)
	next := w.policy
	next.Sequence, next.Keys = 2, []contract.TrustPolicyKeysItem{w.ring.a.entry, w.ring.c.entry, w.ring.test.entry}
	w.store.history = append(w.store.history, signedPolicy(t, next))
	wantCode(t, "the same release under the earlier policy", w.admit(pinned, imageA, nil, w.ring.a), admitted)
	wantCode(t, "a key removed since", w.admit(w.release(rel{
		sequence: 2, policy: first, projection: extendedProjection,
	}), imageA, nil, w.ring.b), CodeOutsidePolicy)
	wantCode(t, "a new sequence under the earlier policy", w.admit(w.release(rel{
		sequence: 3, policy: first, previous: digestOf(pinned),
	}), imageA, nil, w.ring.a), CodeOutsidePolicy)
	wantCode(t, "the pinned sequence under the newer policy", w.admit(w.release(rel{
		sequence: 2, projection: extendedProjection,
	}), imageA, nil, w.ring.a), CodeSequenceOlder)
	wantCode(t, "a release under the newer policy", w.admit(w.release(rel{sequence: 4}), imageA, nil, w.ring.a),
		admitted)
	wantCode(t, "back to the earlier policy", w.admit(w.release(rel{sequence: 5, policy: first}), imageA, nil,
		w.ring.a), CodeOutsidePolicy)
}

// errStoreBroken is the failure of a store or pins that cannot be read.
var errStoreBroken = errors.New("the store cannot be read")

// TestPolicyStoreFailuresAreTriedAgain proves a store that cannot be read, or holds no policy yet, never admits: the
// first is an error with no code, tried again on the next sync, the second release-policy-unknown.
func TestPolicyStoreFailuresAreTriedAgain(t *testing.T) {
	w := newWorld(t, staging, nil)
	w.store.fail = errStoreBroken
	if err := w.admit(w.release(rel{}), imageA, nil, w.ring.a); err == nil || codeOf(err) != "" {
		t.Fatalf("got %v, want an error with no code", err)
	}
	payload := w.release(rel{})
	w.store.fail, w.store.history = nil, nil
	wantCode(t, "no policy yet", w.admit(payload, imageA, nil, w.ring.a), CodePolicyUnknown)
}

// @obligation AC-30
// TestOlderPolicyCannotRestoreTrust proves a release naming an older policy, even for the sequence pinned to it, is
// checked against the current one too: a CI identity the current policy removed and a key it demoted from strict to
// test no longer sign under the older policy at all.
func TestOlderPolicyCannotRestoreTrust(t *testing.T) {
	for _, c := range []struct {
		name, environment, want string
		next                    func(w *world, p *contract.TrustPolicy)
		signer                  func(keyRing) testKey
	}{
		{"a removed CI identity", staging, CodeOutsidePolicy, func(_ *world, p *contract.TrustPolicy) {
			p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{}
		}, pick("ci")},
		{"a key demoted to test", bankSandbox, CodeOutsidePolicy, func(w *world, p *contract.TrustPolicy) {
			demoted := w.ring.a.entry
			demoted.Scope = []string{chain.ScopeTest}
			p.Keys = []contract.TrustPolicyKeysItem{demoted, w.ring.b.entry, w.ring.c.entry, w.ring.test.entry}
		}, pick("a")},
	} {
		w := newWorld(t, c.environment, nil)
		first, next := w.currentDigest(), w.policy
		next.Sequence = 2
		c.next(w, &next)
		_ = w.store.Pin(c.environment, 1, first)
		w.store.history = append(w.store.history, signedPolicy(t, next))
		wantCode(t, c.name, w.admit(w.release(rel{policy: first}), imageA, nil, c.signer(w.ring)), c.want)
	}
}

// @obligation AC-30
// TestReleaseDocumentAndChainLink proves a payload that is not a release of this major version is
// release-outside-policy, and the release right after the chain head must name the head as its previous, so two
// releases claiming different predecessors cannot both run.
func TestReleaseDocumentAndChainLink(t *testing.T) {
	w := newWorld(t, staging, nil)
	notRelease := bytes.Replace(w.release(rel{}), []byte(`"baori.release"`), []byte(`"baori.case"`), 1)
	wantCode(t, "another doc_type", w.admit(notRelease, imageA, nil, w.ring.a), CodeOutsidePolicy)
	nextMajor := bytes.Replace(w.release(rel{}), []byte(`"1.1.0"`), []byte(`"2.0.0"`), 1)
	wantCode(t, "another major version", w.admit(nextMajor, imageA, nil, w.ring.a), CodeOutsidePolicy)
	third := w.release(rel{sequence: 3})
	wantCode(t, "the head", w.admit(third, imageA, nil, w.ring.a), admitted)
	fork := w.release(rel{sequence: 4, previous: "sha256:" + sixtyFour("4f")})
	wantCode(t, "a fork", w.admit(fork, imageA, nil, w.ring.a), CodeSequenceOlder)
	wantCode(t, "no previous", w.admit(w.release(rel{sequence: 4}), imageA, nil, w.ring.a), CodeSequenceOlder)
	wantCode(t, "the next link", w.admit(w.release(rel{sequence: 4, previous: digestOf(third)}), imageA, nil,
		w.ring.a), admitted)
}

// extendedProjection is a projection with other bytes than the default one, for a release of the same sequence.
const extendedProjection = `{"agents":[],"extensions":{}}`

// failingPins is a pin store that cannot be read or written.
type failingPins struct{}

func (failingPins) Admits(string, int64, string) (bool, error) { return false, errStoreBroken }

func (failingPins) Pin(string, int64, string) error { return errStoreBroken }

// @obligation AC-36
// TestPinsFailClosed proves a gate with no pin store admits no release naming an earlier policy, and a pin store that
// cannot be read or written admits nothing, an error with no code tried again on the next sync.
func TestPinsFailClosed(t *testing.T) {
	w := newWorld(t, staging, nil)
	first := w.currentDigest()
	next := w.policy
	next.Sequence = 2
	w.store.history = append(w.store.history, signedPolicy(t, next))
	w.gate.opts.Pins = nil
	wantCode(t, "no pin store", w.admit(w.release(rel{policy: first}), imageA, nil, w.ring.a), CodeOutsidePolicy)
	w.gate.opts.Pins = failingPins{}
	if err := w.admit(w.release(rel{policy: first}), imageA, nil, w.ring.a); err == nil || codeOf(err) != "" {
		t.Fatalf("an unreadable pin gave %v, want an error with no code", err)
	}
	if err := w.admit(w.release(rel{}), imageA, nil, w.ring.a); err == nil || codeOf(err) != "" {
		t.Fatalf("an unwritable pin gave %v, want an error with no code", err)
	}
}
