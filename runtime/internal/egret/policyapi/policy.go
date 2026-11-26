// Package policyapi is the connector's side of the trust policy: the PUT /_baori/v1/policies/{digest} route a person
// sends the next signed policy to, the policy check every desired state passes, the first policy the install command
// carries at enrolment, break glass run on the server itself, and the policy summary observed state reports. The
// signatures are the authentication: nothing here takes a token, a password or a person's confirmation by eye. The C10
// chain rules themselves are the chain verifier's; this package reads, verifies the signers, calls it and stores.
package policyapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The route codes a policy upload is refused with besides the chain codes, as policy-upload.json lists them.
const (
	CodeDigestMismatch   = "digest-mismatch"
	CodeBadBundle        = "bad-bundle"
	CodeWrongMediaType   = "wrong-media-type"
	CodeSignerNotTrusted = "signer-not-trusted"
)

// codeSequenceSkipped is the C10 code of a policy whose sequence is not one more than the current policy's.
const codeSequenceSkipped = "policy-sequence-skipped"

// newChecker compiles the reader schemas an offered policy's shape is checked against.
func newChecker() (*contract.Checker, error) {
	checker, err := contract.New(contract.Reader)
	if err != nil {
		return nil, fmt.Errorf("compiling the reader schemas: %w", err)
	}
	return checker, nil
}

// payloadOf reads the exact policy payload bytes out of a Sigstore bundle without verifying anything: a bundle that is
// not v0.3, holds no well-formed envelope, or carries another payload type is bad-bundle.
func payloadOf(bundle []byte) ([]byte, error) {
	env, err := dsse.EnvelopeOfBundle(bundle)
	if err != nil || env.PayloadType != string(dsse.PayloadTypeTrustPolicy) {
		return nil, chain.Refuse(CodeBadBundle)
	}
	payload, ok := dsse.StrictBase64(env.Payload)
	if !ok {
		return nil, chain.Refuse(CodeBadBundle)
	}
	return payload, nil
}

// readPolicy reads an offered trust policy: its shape by the trust-policy reader schema, then its fields. A policy
// that does not have the shape is bad-bundle.
func readPolicy(checker *contract.Checker, payload []byte) (contract.TrustPolicy, error) {
	if err := checker.CheckBytes("trust-policy", "", payload); err != nil {
		return contract.TrustPolicy{}, chain.Refuse(CodeBadBundle)
	}
	return policyOf(payload)
}

// policyOf reads the fields of a policy this server already accepted, whose shape was checked when it arrived.
func policyOf(payload []byte) (contract.TrustPolicy, error) {
	var policy contract.TrustPolicy
	if err := json.Unmarshal(payload, &policy); err != nil {
		return contract.TrustPolicy{}, chain.Refuse(CodeBadBundle)
	}
	return policy, nil
}

// signersUnder verifies a policy bundle under the keys a trust policy lists, of either scope, and gives each distinct
// key id whose signature verified. CI identities are never in the set, so a CI identity never signs a policy. No
// verified signature, or a signature by a listed key that does not verify, is signer-not-trusted.
func signersUnder(policy contract.TrustPolicy, bundle []byte) ([]string, error) {
	var signers []string
	for _, scope := range []string{chain.ScopeStrict, chain.ScopeTest} {
		keys, err := chain.KeySetOf(policy, scope)
		if err != nil {
			return nil, chain.Refuse(CodeSignerNotTrusted)
		}
		_, verified, err := dsse.VerifyBundle(bundle, keys, string(dsse.PayloadTypeTrustPolicy))
		if err != nil && !isWrongKey(err) {
			return nil, chain.Refuse(CodeSignerNotTrusted)
		}
		signers = appendNew(signers, verified)
	}
	if len(signers) == 0 {
		return nil, chain.Refuse(CodeSignerNotTrusted)
	}
	return signers, nil
}

func isWrongKey(err error) bool {
	var refusal *dsse.Refusal
	return errors.As(err, &refusal) && refusal.Code == dsse.CodeWrongKey
}

func appendNew(into, ids []string) []string {
	for _, id := range ids {
		if !slices.Contains(into, id) {
			into = append(into, id)
		}
	}
	return into
}

// codeOf is the server code an error carries, or state-not-writable for an error with no code, since the policy
// store is the only thing here that fails without one.
func codeOf(err error) string {
	var refusal egret.Refusal
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return chain.CodeStateNotWritable
}
