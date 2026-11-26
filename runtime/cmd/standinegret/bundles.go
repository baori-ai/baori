package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
)

// maxBundleBytes is the most a Sigstore bundle may hold before its base64 goes into a sync reply (sync-reply 1.1.0).
const maxBundleBytes = 1_400_000

// The settings the compose test names the chain's inputs by: the files holding the release and approval bundles, the
// release digest and the trust policy digest and sequence a desired state names. The stand-in reads the files each time
// a mode is set and keeps no schema or policy of its own: a policy travels as its digest and sequence only.
const (
	envReleaseBundle   = "BAORI_STANDIN_RELEASE_BUNDLE"
	envApprovalBundle  = "BAORI_STANDIN_APPROVAL_BUNDLE"
	envReleaseDigest   = "BAORI_STANDIN_RELEASE_DIGEST"
	envPolicyDigest    = "BAORI_STANDIN_POLICY_DIGEST"
	envPolicySequence  = "BAORI_STANDIN_POLICY_SEQUENCE"
	defaultPolicySeq   = 1
	digestPrefix       = "sha256:"
	digestHexLength    = 64
	sequenceBase       = 10
	sequenceBitSize    = 64
	bundleSettingsHint = "set it to the path of a Sigstore bundle v0.3 file of at most 1.4 MB, or leave it empty"
)

// bundles is the chain input the stand-in carries: the exact bytes of the release and approval bundles, held as the
// connector will receive them, and where they are read from.
type bundles struct {
	releasePath, approvalPath string
	release, approval         []byte
	inline                    bool
}

func newBundles(env func(string) string) bundles {
	return bundles{releasePath: env(envReleaseBundle), approvalPath: env(envApprovalBundle)}
}

// load reads both files again. A file that is missing, too big or not a Sigstore bundle gives a sentence that names the
// setting to fix, and leaves what was held as it was.
func (b *bundles) load() error {
	if b.inline {
		return nil
	}
	release, err := readBundle(envReleaseBundle, b.releasePath)
	if err != nil {
		return err
	}
	approval, err := readBundle(envApprovalBundle, b.approvalPath)
	if err != nil {
		return err
	}
	b.release, b.approval = release, approval
	return nil
}

// take holds the bundles a mode request carried, each the standard base64 of its exact bytes, "" for none. From then
// on the files are not read: a compose test hands the bundles over the stand-in's own route rather than through a
// folder shared with the Docker machine, whose file cache may serve a file's earlier bytes.
func (b *bundles) take(release, approval string) error {
	releaseRaw, err := inlineBundle("release_bundle", release)
	if err != nil {
		return err
	}
	approvalRaw, err := inlineBundle("approval_bundle", approval)
	if err != nil {
		return err
	}
	b.release, b.approval, b.inline = releaseRaw, approvalRaw, true
	return nil
}

// inlineBundle reads one bundle a mode request carried; "" is no bundle.
func inlineBundle(field, value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err == nil && len(raw) <= maxBundleBytes {
		_, err = dsse.EnvelopeOfBundle(raw)
	}
	if err != nil || len(raw) > maxBundleBytes {
		return nil, fmt.Errorf("%s is not the base64 of a Sigstore bundle v0.3 of at most 1.4 MB holding a DSSE "+
			"envelope; send one, or leave it empty", field)
	}
	return raw, nil
}

// readBundle reads one bundle file; an empty path is no bundle.
func readBundle(setting, path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("%s names a file that cannot be read: %s; %s", setting, path, bundleSettingsHint)
	}
	if info.Size() > maxBundleBytes {
		return nil, fmt.Errorf("%s names a file over 1.4 MB, which a sync reply cannot carry; %s",
			setting, bundleSettingsHint)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the path is the compose test's own setting, read to be carried
	if err != nil {
		return nil, fmt.Errorf("%s names a file that cannot be read: %s; %s", setting, path, bundleSettingsHint)
	}
	if _, err := dsse.EnvelopeOfBundle(raw); err != nil {
		return nil, fmt.Errorf("%s names a file that is not a Sigstore bundle v0.3 holding a DSSE envelope; %s",
			setting, bundleSettingsHint)
	}
	return raw, nil
}

// reference is the digest a desired state's sigstore_bundle_ref names the release bundle by.
func (b *bundles) reference() (string, bool) {
	if b.release == nil {
		return "", false
	}
	return digestOf(b.release), true
}

// payloadDigest is the digest of the release bundle's payload, the release digest a desired state names it by; "" with
// no release bundle held.
func (b *bundles) payloadDigest() string {
	envelope, err := dsse.EnvelopeOfBundle(b.release)
	payload, decodeErr := base64.StdEncoding.DecodeString(envelope.Payload)
	if b.release == nil || err != nil || decodeErr != nil {
		return ""
	}
	return digestOf(payload)
}

// policyRef reads the trust policy the stand-in names from its settings: a digest and a strictly positive sequence.
// With neither set it names its own stand-in policy.
func policyRef(env func(string) string, fallback egret.TrustPolicyRef) (egret.TrustPolicyRef, error) {
	digest, sequence := env(envPolicyDigest), env(envPolicySequence)
	if digest == "" && sequence == "" {
		return fallback, nil
	}
	if digest == "" {
		digest = fallback.Digest
	}
	if !validDigest(digest) {
		return fallback, fmt.Errorf("%s is not a digest; set it to sha256: and 64 lowercase hex characters", envPolicyDigest)
	}
	number := int64(defaultPolicySeq)
	if sequence != "" {
		parsed, err := strconv.ParseInt(sequence, sequenceBase, sequenceBitSize)
		if err != nil || parsed < 1 {
			return fallback, fmt.Errorf("%s is not a sequence; set it to a whole number of at least 1", envPolicySequence)
		}
		number = parsed
	}
	return egret.TrustPolicyRef{Digest: digest, Sequence: number}, nil
}

func validDigest(value string) bool {
	if len(value) != len(digestPrefix)+digestHexLength || !strings.HasPrefix(value, digestPrefix) {
		return false
	}
	_, err := hex.DecodeString(value[len(digestPrefix):])
	return err == nil && value == strings.ToLower(value)
}

// replyBody is the sync reply for a document and the bundles held: the interval, the document, the contract version
// and the two bundles a Sigstore-carrying Egret adds in sync-reply 1.1.0, each the standard base64 of the exact bytes
// of its file. An envelope goes on the wire as its JSON object; a compact JWS as a string. The reply type writes the
// document, so the bundles are added to what it wrote.
func (b *bundles) replyBody(document string) []byte {
	base, _ := json.Marshal(egret.Reply{IntervalSeconds: 1, Desired: document, ContractVersion: egret.ContractVersion})
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(base, &fields)
	for key, raw := range map[string][]byte{"release_bundle": b.release, "approval_bundle": b.approval} {
		if raw != nil {
			fields[key], _ = json.Marshal(base64.StdEncoding.EncodeToString(raw))
		}
	}
	body, _ := json.Marshal(fields)
	return body
}
