package policyapi

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// signersWorld is a policy in force with two people's presence keys and one silent test key, and an outside key.
type signersWorld struct {
	first, second, silent, outsider testKey
	policy                          chain.Signed
	signers                         seams.PolicySigners
}

func newSignersWorld(t *testing.T) signersWorld {
	t.Helper()
	w := signersWorld{first: newTestKey(t), second: newTestKey(t), silent: newTestKey(t), outsider: newTestKey(t)}
	trust := policyOfKeys(3, chain.DigestOf([]byte("2")), w.first, w.second)
	quiet := w.silent.entry("01J8A2B3C4D5E6F7G8H9J0K1M4")
	quiet.Presence, quiet.Scope = false, []string{chain.ScopeTest}
	trust.Keys = append(trust.Keys, quiet)
	w.policy = signedPolicy(t, trust, w.first)
	w.signers = Signers(&memoryStore{history: []chain.Signed{w.policy}})
	return w
}

const desiredPT = dsse.PayloadTypeC9DesiredState

var desiredBody = []byte(`{"environment":"staging"}`) //nolint:gochecknoglobals // a fixed test body

// @obligation UE-07
// TestUE07PolicySignersVerifiesUnderThePolicyInForce proves Signers verifies a bundle of any payload type under the
// keys of the policy in force: two people's keys give both persons in key order and the person kind, a silent test key
// gives the test-key kind, and the summary of the policy knows no reach people without a people store.
func TestUE07PolicySignersVerifiesUnderThePolicyInForce(t *testing.T) {
	w := newSignersWorld(t)
	ctx := context.Background()
	both, err := w.signers(ctx, bundleOf(t, string(desiredPT), desiredBody, w.second, w.first), desiredPT)
	persons := []string{"01J8A2B3C4D5E6F7G8H9J0K1M2", "01J8A2B3C4D5E6F7G8H9J0K1M3"}
	wantSigned(t, err == nil && both.Kind == seams.SignerPerson && slices.Equal(both.Persons, persons), both, err)
	wantSigned(t, both.PolicyDigest == w.policy.Digest && both.PolicySequence == 3 && len(both.KeyIDs) == 2, both, nil)
	test, err := w.signers(ctx, bundleOf(t, string(desiredPT), desiredBody, w.silent), desiredPT)
	wantSigned(t, err == nil && test.Kind == seams.SignerTestKey && slices.Equal(test.KeyIDs, []string{w.silent.id}),
		test, err)
	summary, err := SummaryOf(w.policy)
	if err != nil || summary.Counts.ReachPeople != 0 || summary.Counts.Keys != 3 {
		t.Fatalf("got %+v, %v, want the counts with no reach people known", summary, err)
	}
}

func wantSigned(t *testing.T, ok bool, signed seams.SignedBy, err error) {
	t.Helper()
	if !ok {
		t.Fatalf("got %+v, %v, want the signers the bundle names", signed, err)
	}
}

// @obligation UE-07
// TestUE07PolicySignersRefusesWhatThePolicyDoesNotSign proves an outside key, a bundle of another payload type and a
// body that is not a bundle are signer-not-trusted; before the first policy it is policy-unknown; a policy that does
// not read is bad-bundle; and a store that does not read is its error.
func TestUE07PolicySignersRefusesWhatThePolicyDoesNotSign(t *testing.T) {
	w := newSignersWorld(t)
	ctx := context.Background()
	refusals := map[string][]byte{
		"an outside key":   bundleOf(t, string(desiredPT), desiredBody, w.outsider),
		"another type":     bundleOf(t, string(dsse.PayloadTypePeopleDocument), desiredBody, w.first),
		"no bundle at all": []byte("{}"),
	}
	for name, bundle := range refusals {
		if _, err := w.signers(ctx, bundle, desiredPT); codeOf(err) != CodeSignerNotTrusted {
			t.Errorf("%s: got %v, want signer-not-trusted", name, err)
		}
	}
	broken := chain.Signed{Digest: chain.DigestOf([]byte("x")), Payload: []byte("x")}
	stores := map[string]*memoryStore{
		chain.CodePolicyUnknown: {}, CodeBadBundle: {history: []chain.Signed{broken}},
	}
	for code, store := range stores {
		if _, err := Signers(store)(ctx, nil, desiredPT); codeOf(err) != code {
			t.Errorf("got %v, want %s", err, code)
		}
	}
	gone := errors.New("disk gone")
	if _, err := Signers(&memoryStore{failRead: gone})(ctx, nil, desiredPT); !errors.Is(err, gone) {
		t.Fatalf("got %v from a store that does not read, want its error", err)
	}
}
