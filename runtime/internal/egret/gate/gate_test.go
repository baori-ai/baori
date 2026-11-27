package gate

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-30
// TestDesiredAndReleaseNameOnePolicy proves a desired state naming another trust policy than the one its release is
// verified under is refused with release-digest-mismatch, while the same policy is admitted.
func TestDesiredAndReleaseNameOnePolicy(t *testing.T) {
	w := newWorld(t, staging, nil)
	payload := w.release(rel{})
	bundle := bundleOf(t, dsse.PayloadTypeRelease, payload, w.ring.a)
	desired := desiredOf(staging, payload, bundle, imageA)
	desired.TrustPolicy.Digest = "sha256:" + sixtyFour("3c")
	wantCode(t, "another policy", w.gate.Admit(context.Background(), desired, bundle, nil), CodeDigestMismatch)
	desired.TrustPolicy.Digest = w.currentDigest()
	wantCode(t, "the same policy", w.gate.Admit(context.Background(), desired, bundle, nil), admitted)
}

// @obligation AC-63
// TestRefusalTriedEverySyncIsAuditedOnce proves a release refused with the same code on every sync leaves one audit
// record, and a new code or another release is recorded again.
func TestRefusalTriedEverySyncIsAuditedOnce(t *testing.T) {
	w := newWorld(t, staging, nil)
	unknown := w.release(rel{policy: "sha256:" + sixtyFour("9e")})
	for range 3 {
		wantCode(t, "a policy this server lacks", w.admit(unknown, imageA, nil, w.ring.a), CodePolicyUnknown)
	}
	wantCode(t, "outside the policy", w.admit(w.release(rel{}), imageA, nil, w.ring.outside), CodeOutsidePolicy)
	if records := auditLines(t, w.audit); len(records) != 2 || records[1].Code != CodeOutsidePolicy {
		t.Fatalf("got %+v, want one record per release and code", records)
	}
}

// TestAGateWithNoAuditLogWritesNothing proves a gate bound to no audit log drops each record and remembers none, so a
// refusal it makes stands with no record.
func TestAGateWithNoAuditLogWritesNothing(t *testing.T) {
	g := &Gate{audited: map[string]string{}}
	g.audit(chain.AuditRecord{Event: "release-refused", Code: CodeProjectionDiffers, Digest: "sha256:a"})
	if len(g.audited) != 0 {
		t.Fatalf("got %v remembered with no audit log", g.audited)
	}
}
