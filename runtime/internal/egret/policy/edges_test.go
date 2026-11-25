package policy

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// TestKeepingACIIdentityIsNoWidening keeps a CI identity with one signature and refuses a changed route without two.
func TestKeepingACIIdentityIsNoWidening(t *testing.T) {
	withGitHub := func(r keyRing) contract.TrustPolicy {
		policy := basePolicy(r)
		addGitHub(&policy)
		return policy
	}
	runOffers(t, withGitHub, []offer{
		{name: "kept", change: withPeople(), signers: byA},
		{
			name: "a new branch", signers: byA, code: codeWideningOne,
			change: func(p *contract.TrustPolicy) {
				p.CIIdentities = []contract.TrustPolicyCIIdentitiesItem{gitHub(githubClaims("refs/heads/next"))}
			},
		},
		{name: "removed", change: withCI(), signers: byA},
	})
}

// TestChangedBytesAreRefusedAndAudited refuses a bundle whose trusted signature does not cover its payload and
// writes the signature code to the audit log.
func TestChangedBytesAreRefusedAndAudited(t *testing.T) {
	s := seed(t)
	next := payloadOf(t, nextOf(t, s.first, withPeople()))
	signed := bundleOf(t, next, s.ring.a)
	other := bundleOf(t, payloadOf(t, nextOf(t, s.first, nil)), s.ring.a)
	var bundle, otherBundle struct {
		MediaType    string        `json:"mediaType"`
		DSSEEnvelope dsse.Envelope `json:"dsseEnvelope"`
	}
	if json.Unmarshal(signed, &bundle) != nil || json.Unmarshal(other, &otherBundle) != nil {
		t.Fatal("the test bundles do not read")
	}
	bundle.DSSEEnvelope.Signatures = otherBundle.DSSEEnvelope.Signatures
	changed, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var refusal *dsse.Refusal
	if _, _, err := s.keeper.Offer(changed); !errors.As(err, &refusal) || refusal.Code != dsse.CodeChangedBytes {
		t.Fatalf("got %v, want changed-bytes", err)
	}
	if !strings.Contains(s.audit.String(), `"code":"changed-bytes"`) {
		t.Fatalf("got the audit log %s, want the refusal", s.audit.String())
	}
}

// TestNotAPolicyIsNotAudited answers signed bytes that are not a policy without an audit record of a chain code.
func TestNotAPolicyIsNotAudited(t *testing.T) {
	s := seed(t)
	if _, _, err := s.keeper.Offer(bundleOf(t, []byte(`[1]`), s.ring.a)); !errors.Is(err, ErrNotPolicy) {
		t.Fatalf("got %v, want ErrNotPolicy", err)
	}
	if s.audit.Len() != 0 {
		t.Fatalf("got the audit log %s, want nothing", s.audit.String())
	}
}

// TestUnreadableTimesAreNotAPolicy refuses a policy whose dates do not read and never opens renewal on them.
func TestUnreadableTimesAreNotAPolicy(t *testing.T) {
	policy := basePolicy(newRing(t))
	policy.ExpiresAt = notATime
	if err := checkLife(policy); !errors.Is(err, ErrNotPolicy) {
		t.Fatalf("got %v, want ErrNotPolicy", err)
	}
	if renewalOpen(policy, at(t, september)) {
		t.Fatal("got renewal open on an expiry that does not read")
	}
	policy.CreatedAt = notATime
	if renewalOpen(policy, at(t, september)) {
		t.Fatal("got renewal open on a creation that does not read")
	}
}

// TestHistoryThatDoesNotReadIsReported refuses a history holding bytes that are not a policy.
func TestHistoryThatDoesNotReadIsReported(t *testing.T) {
	c := newChain(t)
	if _, ok, err := c.CurrentOf(nil); ok || err != nil {
		t.Fatalf("got %v %v, want no policy", ok, err)
	}
	if _, _, err := c.CurrentOf([]chain.Signed{{Payload: []byte("[")}}); !errors.Is(err, ErrNotPolicy) {
		t.Fatalf("got %v, want ErrNotPolicy", err)
	}
	if _, err := c.Parse([]byte(`{"sequence":1}`)); !errors.Is(err, ErrNotPolicy) {
		t.Fatalf("got %v, want ErrNotPolicy", err)
	}
}

// TestACurrentPolicyWithADuplicateKeyIsReported refuses to verify under a policy listing one key id twice.
func TestACurrentPolicyWithADuplicateKeyIsReported(t *testing.T) {
	c := newChain(t)
	ring := newRing(t)
	policy := basePolicy(ring)
	policy.Keys = append(policy.Keys, policy.Keys[0])
	current := currentOf(t, policy)
	_, err := c.Accept(current, bundleOf(t, payloadOf(t, nextOf(t, current, nil)), ring.a), at(t, september))
	if err == nil {
		t.Fatal("got a policy verified under a duplicate key")
	}
}

// TestAPayloadThatIsNotBase64IsNotAPolicy refuses a break glass bundle whose payload does not decode.
func TestAPayloadThatIsNotBase64IsNotAPolicy(t *testing.T) {
	envelope := dsse.Envelope{PayloadType: PayloadType, Payload: "e30", Signatures: []dsse.Signature{{
		KeyID: "k", Sig: base64.StdEncoding.EncodeToString([]byte("s")),
	}}}
	raw, err := json.Marshal(map[string]any{"mediaType": dsse.BundleMediaType, "dsseEnvelope": envelope})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claimedPayload(raw); err == nil {
		t.Fatal("got a payload that is not base64 read")
	}
}

// TestFolderErrorsAreReported reports a policy folder that went away and an audit log that cannot open.
func TestFolderErrorsAreReported(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(store.dir, auditName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.OpenAudit(); err == nil {
		t.Fatal("got an audit log opened on a folder")
	}
	if err := os.RemoveAll(store.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := store.HeldUntil(); err == nil {
		t.Fatal("got a hold read from a missing folder")
	}
	if _, _, err := store.Current(); err == nil {
		t.Fatal("got a policy read from a missing folder")
	}
	if err := store.Append(signedOf(t, firstPolicy(newRing(t)))); err == nil {
		t.Fatal("got a policy appended to a missing folder")
	}
}
