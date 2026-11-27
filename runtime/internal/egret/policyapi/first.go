package policyapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The environment names of the install command that carry the first trust policy and its Sigstore bundle as files,
// and the digest of that first policy the install command carries.
const (
	EnvPolicyFile   = "BAORI_TRUST_POLICY_FILE"
	EnvBundleFile   = "BAORI_TRUST_POLICY_BUNDLE_FILE"
	EnvPolicyDigest = "BAORI_TRUST_POLICY_DIGEST"
)

// Files names a trust policy file and its Sigstore bundle file on the server, and the digest the policy must have when
// the command that names them carries one.
type Files struct {
	Policy string
	Bundle string
	Digest string
}

// signedFiles is a policy and its bundle as read from files: the policy file holds the exact payload bytes the bundle
// carries.
type signedFiles struct {
	payload []byte
	bundle  []byte
}

// First is the chain verifier's check of a first policy, given the exact bytes of its Sigstore bundle: sequence 1,
// previous null, the shape rules, and signed by keys it lists itself, as many as it requires. It gives the policy
// signed, or chain.Refuse with the named C10 code.
type First func(bundle []byte) (chain.Signed, error)

// Install puts the first trust policy the install command carries on the server, checked by machine: no step waits
// for a person to compare anything.
type Install struct {
	Store chain.PolicyStore
	First First
}

// Run reads the policy and its bundle, checks the policy's digest against the one the install command carries when it
// carries one (digest-mismatch), lets the chain verifier check the first policy and stores it. Run again with the
// policy already in force it changes nothing; a server already holding another policy refuses it, because only a
// signed upload or break glass continues a chain.
func (i Install) Run(ctx context.Context, files Files) error {
	read, err := readFiles(ctx, files)
	if err != nil {
		return err
	}
	if files.Digest != "" && chain.DigestOf(read.payload) != files.Digest {
		return chain.Refuse(CodeDigestMismatch)
	}
	first, err := i.First(read.bundle)
	if err != nil {
		return err
	}
	current, found, err := i.Store.Current()
	if err != nil {
		return fmt.Errorf("reading the policy store: %w", err)
	}
	if found {
		if current.Digest == first.Digest {
			return nil
		}
		return chain.Refuse(codeSequenceSkipped)
	}
	if err := i.Store.Append(first); err != nil {
		return fmt.Errorf("storing the first trust policy: %w", err)
	}
	return nil
}

// FromEnv is Run over the files the install command names in BAORI_TRUST_POLICY_FILE and
// BAORI_TRUST_POLICY_BUNDLE_FILE, with the digest it carries in BAORI_TRUST_POLICY_DIGEST, as the connector runs it
// before it sends the enrol request.
func (i Install) FromEnv(env func(string) string) func(context.Context) error {
	return func(ctx context.Context) error {
		files := Files{Policy: env(EnvPolicyFile), Bundle: env(EnvBundleFile), Digest: env(EnvPolicyDigest)}
		if files.Policy == "" || files.Bundle == "" {
			return errors.New("the install command names no first trust policy; run the install command Egret " +
				"wrote again, which sets " + EnvPolicyFile + " and " + EnvBundleFile)
		}
		return i.Run(ctx, files)
	}
}

// readFiles reads a policy and its bundle, each at most the policy route's body limit, and checks the policy file
// holds the bundle's payload byte for byte.
func readFiles(ctx context.Context, files Files) (signedFiles, error) {
	if err := ctx.Err(); err != nil {
		return signedFiles{}, err
	}
	payload, err := readLimited(files.Policy)
	if err != nil {
		return signedFiles{}, err
	}
	bundle, err := readLimited(files.Bundle)
	if err != nil {
		return signedFiles{}, err
	}
	carried, err := payloadOf(bundle)
	if err != nil {
		return signedFiles{}, err
	}
	if !bytes.Equal(carried, payload) {
		return signedFiles{}, chain.Refuse(CodeDigestMismatch)
	}
	return signedFiles{payload: payload, bundle: bundle}, nil
}

func readLimited(path string) ([]byte, error) {
	file, err := os.Open(path) //nolint:gosec // a file the person names on their own server, read and never run
	if err != nil {
		return nil, fmt.Errorf("opening a trust policy file; check the path the command names: %w", err)
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, chain.PolicyMaxBody+1))
	if err != nil {
		return nil, fmt.Errorf("reading a trust policy file: %w", err)
	}
	if int64(len(raw)) > chain.PolicyMaxBody {
		return nil, chain.Refuse(chain.CodeBodyTooLarge)
	}
	return raw, nil
}

// first answers an upload that is a first policy question (FR-9): on a server with no policy in force it enrols the
// first policy only when FirstDigest is set and equals the path and body digest, checked by the First chain verifier;
// on an enrolled server a policy with sequence 1 is first-policy-already-enrolled and the setting is ignored. done is
// false for any other upload, which the signed path answers.
func (h *handler) first(next chain.Signed) (int, bool, error) {
	_, found, err := h.opts.Store.Current()
	if err != nil {
		return 0, true, err
	}
	if found {
		if isFirstPolicy(next.Payload) {
			return 0, true, chain.Refuse(chain.CodeFirstPolicyAlreadyEnrolled)
		}
		return 0, false, nil
	}
	status, err := h.enrol(next)
	return status, true, err
}

// enrol checks and stores the first policy on a server with none, and writes the audit record of the enrolment. A
// route wired with no First verifier takes no first policy at all: signer-not-trusted, as before FR-9.
func (h *handler) enrol(next chain.Signed) (int, error) {
	if h.opts.First == nil {
		return 0, chain.Refuse(CodeSignerNotTrusted)
	}
	if h.opts.FirstDigest == "" {
		return 0, chain.Refuse(chain.CodeFirstPolicyNoSetting)
	}
	if next.Digest != h.opts.FirstDigest {
		return 0, chain.Refuse(chain.CodeFirstPolicyDigestMismatch)
	}
	first, err := h.opts.First(next.Bundle)
	if err != nil {
		return 0, err
	}
	if first.Digest != next.Digest {
		return 0, chain.Refuse(chain.CodeFirstPolicyDigestMismatch)
	}
	if err := h.opts.Store.Append(first); err != nil {
		return 0, err
	}
	record := chain.AuditRecord{Event: chain.EventPolicyAccepted, Code: "first-policy-enrolled", Digest: first.Digest}
	if len(first.Signers) > 0 {
		record.KeyID = first.Signers[0]
	}
	h.record(record)
	h.appended(first)
	return http.StatusCreated, nil
}

// isFirstPolicy reports whether a payload reads as a first policy, sequence 1. Only the refusal code depends on it:
// nothing is stored from it.
func isFirstPolicy(payload []byte) bool {
	var shape struct {
		Sequence int64 `json:"sequence"`
	}
	return json.Unmarshal(payload, &shape) == nil && shape.Sequence == 1
}
