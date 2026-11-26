package gate

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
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
// workflow as the subject. A keyless bundle that does not match the pin is release-outside-policy.
func TestKeylessCIIdentityReleasesToStaging(t *testing.T) {
	github := keylessCI("github", map[string]string{
		claimRepository: "11", "repository_owner_id": "22", claimWorkflow: workflowRef,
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
		if len(pins) != 1 || !reflect.DeepEqual(pins[0], pin) {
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
	forged, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": envelope})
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
