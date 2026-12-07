package policyapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/gate"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// WithCIKeys is the policy signer check with CI stored keys (13.5): a desired state that no key of the policy in force
// signed may still be signed by a CI identity of that policy that signs with a key, for test environments. Its
// key_id must be the digest of its public key, as the gate checks a stored-key CI release, so a key cannot be listed
// under another id. Such a desired state is the CI kind, for a test environment of the policy only; production still
// needs a person. Removing the identity from the trust policy revokes the key at once. Every other payload type, and
// every other refusal, is the signers' own: a CI key never signs a policy, a people document, a pull or a rollback.
// No key is ever logged or named in an error.
func WithCIKeys(store chain.PolicyStore, signers seams.PolicySigners) seams.PolicySigners {
	return func(ctx context.Context, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, error) {
		signed, err := signers(ctx, bundle, pt)
		if err == nil || pt != dsse.PayloadTypeC9DesiredState || !notTrusted(err) {
			return signed, err
		}
		ci, ok, ciErr := ciKeySigned(store, bundle, pt)
		if ciErr != nil {
			return seams.SignedBy{}, ciErr
		}
		if !ok {
			return signed, err
		}
		return ci, nil
	}
}

// notTrusted reports whether the signers refused a bundle as signed by no key of the policy in force.
func notTrusted(err error) bool {
	var refusal egret.Refusal
	return errors.As(err, &refusal) && refusal.Code == CodeSignerNotTrusted
}

// ciKeySigned verifies a desired state under the stored CI keys of the policy in force. It is false when no CI key
// signed it or it names an environment that is not a test environment of the policy.
func ciKeySigned(store chain.PolicyStore, bundle []byte, pt dsse.PayloadType) (seams.SignedBy, bool, error) {
	current, found, err := store.Current()
	if err != nil {
		return seams.SignedBy{}, false, fmt.Errorf("reading the policy in force: %w", err)
	}
	if !found {
		return seams.SignedBy{}, false, nil
	}
	trust, err := policyOf(current.Payload)
	if err != nil {
		return seams.SignedBy{}, false, err
	}
	set, err := gate.CIKeySetOf(trust)
	if err != nil {
		return seams.SignedBy{}, false, nil //nolint:nilerr // a CI key set that does not build signs nothing
	}
	payload, keyIDs, err := dsse.VerifyBundle(bundle, set, string(pt))
	if err != nil || len(keyIDs) == 0 || !testEnvironment(trust, payload) {
		return seams.SignedBy{}, false, nil //nolint:nilerr // no CI key signed it, so the signers' refusal stands
	}
	return seams.SignedBy{
		KeyIDs: keyIDs, Kind: seams.SignerCI, PolicyDigest: current.Digest, PolicySequence: trust.Sequence,
		Policy: trust,
	}, true, nil
}

// testEnvironment reports whether a desired state names an environment the policy keeps test rules for, the one
// scope a CI identity signs for.
func testEnvironment(trust contract.TrustPolicy, payload []byte) bool {
	var desired struct {
		Environment string `json:"environment"`
	}
	if json.Unmarshal(payload, &desired) != nil {
		return false
	}
	environment, named := trust.Environments[desired.Environment]
	return named && environment.Rules == chain.ScopeTest
}
