package egret

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

const (
	canaryEmail = "canary.person@example.invalid"
	canaryPhone = "+31600000000"
	canarySig   = "CANARYSIGNATURE0123456789"
)

type policyDoc struct {
	DesiredState
	TrustPolicy map[string]any `json:"trust_policy"`
}

func carryingEnvelope() map[string]any {
	payload := base64.StdEncoding.EncodeToString([]byte(`{"reach":["` + canaryEmail + `","` + canaryPhone + `"]}`))
	return map[string]any{
		"digest": "sha256:" + strings.Repeat("a", 64), "sequence": 3,
		"envelope": map[string]any{
			"payloadType": string(dsse.PayloadTypeTrustPolicy), "payload": payload,
			"signatures": []map[string]string{{"keyid": kidEgret1, "sig": canarySig}},
		},
	}
}

func signedPolicyDoc(t *testing.T, policy map[string]any, now time.Time) (Pinned, string) {
	t.Helper()
	root, doc := newKey(t), newKey(t)
	desired := DesiredState{Freshness: freshAt(now, 1), ContractVersion: ContractVersion}
	return pinnedOf(root, doc, kidEgret1), signEnv(t, doc, kidEgret1, dsse.PayloadTypeC9DesiredState,
		policyDoc{DesiredState: desired, TrustPolicy: policy})
}

// @obligation AC-9
// AC-9: a desired state signed by the pinned document key that still carries a trust policy envelope beside its digest
// and sequence is refused with document-shape before any field of it is used, and one carrying the digest and
// sequence alone is read.
func TestAc9DesiredStateCarryingAPolicyEnvelopeIsRefusedWithDocumentShape(t *testing.T) {
	now := time.Unix(4000, 0)
	pinned, raw := signedPolicyDoc(t, carryingEnvelope(), now)
	var into DesiredState
	_, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, raw, now, &into)
	if !errors.Is(err, ErrShape) || codeOf(err) != "document-shape" {
		t.Fatalf("got %v, want document-shape", err)
	}
	pinned, raw = signedPolicyDoc(t, map[string]any{"digest": "sha256:" + strings.Repeat("a", 64), "sequence": 3}, now)
	if _, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, raw, now, &into); err != nil {
		t.Fatalf("a desired state with a digest and sequence was refused: %v", err)
	}
	if into.TrustPolicy.Sequence != 3 || into.TrustPolicy.Digest != "sha256:"+strings.Repeat("a", 64) {
		t.Fatalf("the digest and sequence were not read: %+v", into.TrustPolicy)
	}
}

// @obligation AC-10
// AC-10: the refusal of a desired state that carries a policy envelope holds only its code, never the canary email or
// number of the envelope payload nor its signature.
func TestAc10RefusalOfAPolicyEnvelopeHoldsOnlyTheCode(t *testing.T) {
	now := time.Unix(4000, 0)
	pinned, raw := signedPolicyDoc(t, carryingEnvelope(), now)
	_, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, raw, now, &DesiredState{})
	var refusal Refusal
	if !errors.As(err, &refusal) || refusal != ErrShape {
		t.Fatalf("got %v, want the document-shape refusal alone", err)
	}
	for _, text := range []string{err.Error(), refusal.Sentence()} {
		for _, secret := range []string{canaryEmail, canaryPhone, canarySig, "reach", "envelope"} {
			if strings.Contains(text, secret) {
				t.Fatalf("the refusal %q holds %q", text, secret)
			}
		}
	}
}
