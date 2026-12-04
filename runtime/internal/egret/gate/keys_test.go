package gate

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

type pinnedKeyless struct {
	ok bool
}

func (p pinnedKeyless) Verify([]byte, dsse.PayloadType) ([]byte, error) {
	if p.ok {
		return []byte(`{}`), nil
	}
	return nil, dsse.Refuse(dsse.CodeIdentityMismatch)
}

const workflowRef = "acme/shop/.github/workflows/r.yml@refs/heads/main"

func keylessCI(provider string, claims map[string]string) contract.TrustPolicyCIIdentitiesItem {
	raw := map[string]json.RawMessage{}
	for name, value := range claims {
		quoted, _ := json.Marshal(value)
		raw[name] = quoted
	}
	return contract.TrustPolicyCIIdentitiesItem{
		Provider: provider, Issuer: "https://issuer.example", Label: provider, AddedAt: addedAt,
		Scope: []string{chain.ScopeTest}, Signing: signingKeyless, Claims: raw,
	}
}

// @obligation AC-30
// TestKeylessCIIdentityReleasesToStaging proves a CI identity that signs keylessly releases to staging through
// dsse/keyless, pinned on its stable ids: GitHub's repository and owner ids as Fulcio claims 1.15 and 1.17 with the
// workflow as the subject. A keyless bundle that does not match the pin is release-outside-policy. The release is
// checked once to admit it, and again to name its signer kind in the ledger (ruling 16).
func TestKeylessCIIdentityReleasesToStaging(t *testing.T) {
	github := keylessCI("github", map[string]string{
		claimRepository: "11", claimOwner: "22", claimWorkflow: workflowRef,
	})
	for name, ok := range map[string]bool{"a matching keyless signer": true, "another keyless signer": false} {
		w := newWorld(t, staging, func(p *contract.TrustPolicy) {
			p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{github}
			p.ReleasesFrom = roadCI
		})
		var pins []keyless.Identity
		w.gate.opts.Keyless = func(id keyless.Identity) Keyless {
			pins = append(pins, id)
			return pinnedKeyless{ok: ok}
		}
		want := CodeOutsidePolicy
		if ok {
			want = admitted
		}
		wantCode(t, name, w.admit(w.release(rel{}), imageA, nil, w.ring.outside), want)
		pin := keyless.Identity{
			Issuer: "https://issuer.example", SubjectURI: "https://github.com/" + workflowRef,
			Claims: map[string]string{keyless.SourceRepositoryIdentifier: "11", keyless.SourceRepositoryOwnerIdentifier: "22"},
		}
		other := func(got keyless.Identity) bool { return !reflect.DeepEqual(got, pin) }
		if len(pins) == 0 || slices.ContainsFunc(pins, other) {
			t.Fatalf("%s: pinned %+v, want %+v", name, pins, pin)
		}
	}
}

// TestKeylessPins proves which CI identities have a keyless pin: GitLab by project and namespace ids with its CI config
// as the subject; a provider without one, an identity that signs with a key and one lacking a stable id have none.
func TestKeylessPins(t *testing.T) {
	gitlab, ok := identityOf(keylessCI("gitlab", map[string]string{
		"project_id": "1", "namespace_id": "2", "ci_config_ref_uri": "gitlab.com/acme/shop//.gitlab-ci.yml@refs/heads/main",
	}))
	if !ok || gitlab.SubjectURI != "https://gitlab.com/acme/shop//.gitlab-ci.yml@refs/heads/main" {
		t.Fatalf("got %+v %v, want the GitLab pin", gitlab, ok)
	}
	noPin := map[string]contract.TrustPolicyCIIdentitiesItem{
		"buildkite":      keylessCI("buildkite", map[string]string{"organization_id": "1", "pipeline_id": "2"}),
		"a missing id":   keylessCI("github", map[string]string{claimRepository: "1", claimWorkflow: "x"}),
		"signing by key": {Provider: "github", Signing: signingKey},
	}
	for name, identity := range noPin {
		if _, ok := identityOf(identity); ok {
			t.Fatalf("%s: got a keyless pin", name)
		}
	}
	verifier := KeylessUnder(nil, time.Now)(gitlab)
	if _, err := verifier.Verify([]byte(`{}`), dsse.PayloadTypeRelease); err == nil {
		t.Fatal("a keyless verifier with no trusted root verified a bundle")
	}
}

// TestCIKeys proves how a CI identity that signs with a key is checked, as the policy names no algorithm for it: the
// scheme follows its key, ECDSA P-256 or RSA with PKCS#1 v1.5, and an identity whose key_id is not the digest of its
// public key, or whose key does not read, is left out.
func TestCIKeys(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(rsaKey.Public())
	if err != nil {
		t.Fatal(err)
	}
	identity := func(der []byte, keyID string) contract.TrustPolicyCIIdentitiesItem {
		id, public := contract.Digest(keyID), base64.StdEncoding.EncodeToString(der)
		return contract.TrustPolicyCIIdentitiesItem{Signing: signingKey, KeyID: &id, PublicKey: &public}
	}
	if key, ok := ciKey(identity(der, chain.DigestOf(der))); !ok || key.Scheme != dsse.SchemeRSAPKCS1v15SHA256 {
		t.Fatalf("got %+v %v, want an RSA PKCS#1 v1.5 key", key, ok)
	}
	notBase64 := "%%"
	bad := map[string]contract.TrustPolicyCIIdentitiesItem{
		"another key id": identity(der, chain.DigestOf([]byte("x"))),
		"not a key":      identity([]byte("x"), chain.DigestOf([]byte("x"))),
		"not base64":     {Signing: signingKey, KeyID: identity(der, "").KeyID, PublicKey: &notBase64},
		"keyless":        {Signing: signingKeyless},
	}
	for name, one := range bad {
		if _, ok := ciKey(one); ok {
			t.Fatalf("%s: got a key", name)
		}
	}
}

// TestChangedBytesKeepTheirCode proves a release whose signature by a policy key does not verify is refused with the
// dsse changed-bytes code, counted under signature, not admitted under another key.
func TestChangedBytesKeepTheirCode(t *testing.T) {
	w := newWorld(t, staging, nil)
	payload := w.release(rel{})
	other := bundleOf(t, dsse.PayloadTypeRelease, w.release(rel{sequence: 9}), w.ring.a)
	var otherParsed struct {
		Envelope dsse.Envelope `json:"dsseEnvelope"`
	}
	if err := json.Unmarshal(other, &otherParsed); err != nil {
		t.Fatal(err)
	}
	envelope := dsse.Envelope{
		PayloadType: string(dsse.PayloadTypeRelease),
		Payload:     base64.StdEncoding.EncodeToString(payload), Signatures: otherParsed.Envelope.Signatures,
	}
	forged, err := json.Marshal(map[string]any{mediaField: dsse.BundleMediaType, envelopeField: envelope})
	if err != nil {
		t.Fatal(err)
	}
	err = w.gate.Admit(t.Context(), desiredOf(staging, payload, forged, imageA), forged, nil)
	wantCode(t, "a signature over other bytes", err, string(dsse.CodeChangedBytes))
}

// @obligation AC-72
// TestEveryCodeHasAFixSentence proves every code the gate refuses with is a server code of chain.ServerCodes with its
// own sentence that tells the person what to do, the two-person rule naming a different person.
func TestEveryCodeHasAFixSentence(t *testing.T) {
	fallback := chain.Sentence("no-such-code")
	for _, code := range append(Codes(), codeSandboxMissing) {
		if !slices.Contains(chain.ServerCodes(), code) || chain.Sentence(code) == fallback {
			t.Fatalf("%s has no server sentence", code)
		}
		if _, ok := chain.ClassOf(code); !ok {
			t.Fatalf("%s has no refusal class", code)
		}
	}
	if sentence := chain.Sentence(CodeTwoPerson); !strings.Contains(sentence, "person other than") {
		t.Fatalf("got %q, want it to ask for a different person", sentence)
	}
}

// githubKeyless is a keyless GitHub CI identity of the test policies.
func githubKeyless() contract.TrustPolicyCIIdentitiesItem {
	return keylessCI("github", map[string]string{
		claimRepository: "11", claimOwner: "22", claimWorkflow: workflowRef,
	})
}

// @obligation AC-30
// @obligation AC-31
// TestKeylessCICountsBesideAKey proves a keyless CI signature is checked even when a key signed too: under
// releases_from ci a staging release signed keylessly and by a laptop key, and a production release signed keylessly
// and co-signed by a presence key, both come by the CI road.
func TestKeylessCICountsBesideAKey(t *testing.T) {
	ciRoad := func(p *contract.TrustPolicy) {
		p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{githubKeyless()}
		p.ReleasesFrom = roadCI
	}
	trusted := func(keyless.Identity) Keyless { return pinnedKeyless{ok: true} }
	stage := newWorld(t, staging, ciRoad)
	stage.gate.opts.Keyless = trusted
	wantCode(t, "keyless and a laptop key in staging", stage.admit(stage.release(rel{}), imageA, nil, stage.ring.a),
		admitted)
	prod := newWorld(t, Production, ciRoad)
	prod.gate.opts.Keyless = trusted
	payload := prod.release(rel{})
	approval := prod.approval(statement{sequence: 1, releases: []string{digestOf(payload)}}, prod.ring.c)
	wantCode(t, "keyless and a co-signature in production", prod.admit(payload, imageA, approval, prod.ring.b),
		admitted)
}

// @obligation AC-30
// TestCISignaturesCountForTheirScope proves a CI signature counts for the test scope it holds: under releases_from ci
// a strict environment takes a strict key with the CI signature as its road, while a CI identity whose scope is not
// test, which the policy schema already refuses, is never trusted.
func TestCISignaturesCountForTheirScope(t *testing.T) {
	strict := newWorld(t, bankSandbox, func(p *contract.TrustPolicy) { p.ReleasesFrom = roadCI })
	wantCode(t, "a strict key and CI for a strict environment", strict.admit(strict.release(rel{}), imageA, nil,
		strict.ring.a, strict.ring.ci), admitted)
	identity := strict.policy.CIIdentities[0]
	if !ciTrusted(identity, strict.policy) {
		t.Fatal("a CI identity of the test scope was not trusted")
	}
	identity.Scope = []string{chain.ScopeStrict}
	if ciTrusted(identity, strict.policy) {
		t.Fatal("a CI identity outside the test scope was trusted")
	}
}

// The Build Trigger of the recorded run, and another event a policy may list.
const (
	eventPush     = "push"
	eventDispatch = "workflow_dispatch"
)

// recordedRun is the GitHub identity of the recorded sigstore-js provenance bundle, whose certificate carries Source
// Repository Ref refs/heads/main and Build Trigger push, with the run claims a policy names.
func recordedRun(ref string, events any) contract.TrustPolicyCIIdentitiesItem {
	identity := keylessCI("github", map[string]string{
		claimRepository: "495574555", claimOwner: "71096353",
		claimWorkflow: "sigstore/sigstore-js/.github/workflows/release.yml@refs/heads/main", claimRef: ref,
	})
	identity.Issuer = "https://token.actions.githubusercontent.com"
	identity.Claims[claimEvent], _ = json.Marshal(events)
	return identity
}

// verifyRecorded checks the recorded provenance bundle with the real keyless verifier under the pin of a policy
// identity, offline against the recorded root, and gives the refusal code, "" when it verified.
func verifyRecorded(t *testing.T, identity contract.TrustPolicyCIIdentitiesItem) string {
	t.Helper()
	const kit = "../../../../packages/contract/conformance/signing/"
	pin, ok := identityOf(identity)
	if !ok {
		t.Fatalf("got no keyless pin for %+v", identity.Claims)
	}
	rawRoot, err := os.ReadFile(kit + "roots/current.json")
	if err != nil {
		t.Fatal(err)
	}
	root, err := keyless.LoadTrustedRoot(rawRoot)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile(kit + "keyless/sigstore-js-2.0.0-provenance.sigstore.json")
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC) }
	_, err = KeylessUnder(root, now)(pin).Verify(bundle, "application/vnd.in-toto+json")
	var refusal *dsse.Refusal
	if errors.As(err, &refusal) {
		return string(refusal.Code)
	}
	if err != nil {
		t.Fatalf("got %v, want a dsse refusal", err)
	}
	return ""
}

// @obligation AC-701
// TestAC701APullRequestTriggerWithTheRightWorkflowRefIsRefused proves the gate's keyless pin reads the policy's ref
// and event_name: a run on the policy's ref whose Build Trigger is not one of the listed events, such as a pull
// request run, is identity-mismatch, as is a run on another ref, and the gate refuses the release.
func TestAC701APullRequestTriggerWithTheRightWorkflowRefIsRefused(t *testing.T) {
	pin, ok := identityOf(recordedRun("refs/heads/main", []string{eventPush, eventDispatch}))
	if !ok || pin.Claims[keyless.OIDSourceRepositoryRef] != "refs/heads/main" ||
		!slices.Equal(pin.AnyOf[keyless.OIDBuildTrigger], []string{eventPush, eventDispatch}) {
		t.Fatalf("AC-701: got %+v %v, want the ref exact and the events one-of", pin, ok)
	}
	refused := map[string]contract.TrustPolicyCIIdentitiesItem{
		"a push run where only pull_request is listed": recordedRun("refs/heads/main", []string{"pull_request"}),
		"a push run where only one other event is":     recordedRun("refs/heads/main", eventDispatch),
		"another ref": recordedRun("refs/heads/dev", []string{eventPush}),
	}
	for name, identity := range refused {
		if got := verifyRecorded(t, identity); got != string(dsse.CodeIdentityMismatch) {
			t.Errorf("AC-701 %s: got %q, want identity-mismatch", name, got)
		}
	}
	noPin := map[string]contract.TrustPolicyCIIdentitiesItem{
		"a ref prefix":      recordedRun("refs/heads/*", []string{eventPush}),
		"an empty ref":      recordedRun("", []string{eventPush}),
		"no events":         recordedRun("refs/heads/main", []string{}),
		"an empty event":    recordedRun("refs/heads/main", []string{""}),
		"events not a list": recordedRun("refs/heads/main", map[string]bool{eventPush: true}),
	}
	for name, identity := range noPin {
		if _, ok := identityOf(identity); ok {
			t.Errorf("AC-701 %s: got a keyless pin, want none", name)
		}
	}
	w := newWorld(t, staging, func(p *contract.TrustPolicy) {
		p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{recordedRun("refs/heads/main", []string{eventPush})}
		p.ReleasesFrom = roadCI
	})
	var pins []keyless.Identity
	w.gate.opts.Keyless = func(id keyless.Identity) Keyless {
		pins = append(pins, id)
		return pinnedKeyless{ok: false}
	}
	wantCode(t, "AC-701 a run off the pin", w.admit(w.release(rel{}), imageA, nil, w.ring.outside), CodeOutsidePolicy)
	if len(pins) == 0 || !slices.Equal(pins[0].AnyOf[keyless.OIDBuildTrigger], []string{eventPush}) {
		t.Fatalf("AC-701: the gate pinned %+v, want the events one-of", pins)
	}
}

// @obligation AC-702
// TestAC702APushOnThePolicysNamedRefPasses proves a push run on the policy's named ref verifies under the pin the
// gate builds, with the events listed as a list or as one value, and with no run claims named at all.
func TestAC702APushOnThePolicysNamedRefPasses(t *testing.T) {
	passes := map[string]contract.TrustPolicyCIIdentitiesItem{
		"push on the list":  recordedRun("refs/heads/main", []string{eventPush, eventDispatch}),
		"push as one value": recordedRun("refs/heads/main", eventPush),
	}
	for name, identity := range passes {
		if got := verifyRecorded(t, identity); got != "" {
			t.Errorf("AC-702 %s: got %q, want it verified", name, got)
		}
	}
	bare := recordedRun("refs/heads/main", eventPush)
	delete(bare.Claims, claimRef)
	delete(bare.Claims, claimEvent)
	if got := verifyRecorded(t, bare); got != "" {
		t.Errorf("AC-702 no run claims: got %q, want it verified", got)
	}
}
