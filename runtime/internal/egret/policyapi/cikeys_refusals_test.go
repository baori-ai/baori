package policyapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// untrusting is a signer check that refuses every bundle as signed by no key of the policy in force, so the CI key
// check behind it is what decides.
func untrusting(context.Context, []byte, dsse.PayloadType) (seams.SignedBy, error) {
	return seams.SignedBy{}, chain.Refuse(CodeSignerNotTrusted)
}

// @obligation AC-61
// TestAC61ACIKeyCheckThatCannotReadThePolicyFailsAndNamesNoKey proves a policy store that does not read fails the
// check rather than letting a CI key sign, and the error names no key.
func TestAC61ACIKeyCheckThatCannotReadThePolicyFailsAndNamesNoKey(t *testing.T) {
	w := newCIKeyWorld(t, nil)
	broken := &memoryStore{failRead: errors.New("disk gone")}
	signed, err := WithCIKeys(broken, untrusting)(context.Background(), w.desiredFor(t, stagingName, w.ci), desiredPT)
	if err == nil || notTrusted(err) || len(signed.KeyIDs) != 0 || strings.Contains(err.Error(), w.ci.spki) {
		t.Fatalf("got %+v %v, want the store's failure and no key", signed, err)
	}
}

// @obligation AC-61
// TestAC61ACIKeySignsNothingWithNoPolicyABrokenPolicyOrABrokenKeySet proves the signers' own refusal stands when no
// policy is in force, when the policy in force does not read, when it lists one CI key twice so its key set does not
// build, and when the desired state the CI key signed names its environment as
// anything but text.
func TestAC61ACIKeySignsNothingWithNoPolicyABrokenPolicyOrABrokenKeySet(t *testing.T) {
	ctx := context.Background()
	w := newCIKeyWorld(t, nil)
	desired := w.desiredFor(t, stagingName, w.ci)
	signed, err := WithCIKeys(&memoryStore{}, untrusting)(ctx, desired, desiredPT)
	w.wantRefused(t, "no policy in force", signed, err)
	unread := &memoryStore{history: []chain.Signed{{Digest: chain.DigestOf([]byte("x")), Payload: []byte("not json")}}}
	if _, err := WithCIKeys(unread, untrusting)(ctx, desired, desiredPT); codeOf(err) != CodeBadBundle {
		t.Fatalf("a policy in force that does not read gave %v, want bad-bundle", err)
	}
	twice := newCIKeyWorld(t, nil)
	twice.trust.CIIdentities = append(twice.trust.CIIdentities, twice.trust.CIIdentities[0])
	twice.store.history = []chain.Signed{signedPolicy(t, twice.trust, twice.first)}
	signed, err = twice.signers(ctx, twice.desiredFor(t, stagingName, twice.ci), desiredPT)
	twice.wantRefused(t, "a CI key listed twice", signed, err)
	garbled := bundleOf(t, string(desiredPT), []byte(`{"environment":5}`), w.ci)
	signed, err = w.signers(ctx, garbled, desiredPT)
	w.wantRefused(t, "a desired state whose environment is not text", signed, err)
}
