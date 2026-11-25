// Package chain holds the connector's seams for the Egret chain (C10): the trust policy history, the policy check on
// every desired state, the source store, the server builder, the image layout reader and the release gate, together
// with every refusal code the server answers with its sentence, the two /_baori/v1 routes, the key set a trust policy
// names, and the refusal writer, body limit and per-route rate limiter those routes share. apply.Pipeline runs
// PolicyCheck, then ReleaseGate, then the executor. The /_baori/v1 handlers stay thin: parse, call this package, and
// answer the named code.
package chain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// Signed is one signed document the server holds after it verified it: a trust policy or a release. Digest is the
// sha256 of the exact payload bytes, as DigestOf writes it; Payload is those bytes; Bundle is the exact bytes of the
// Sigstore bundle that carried them; Signers lists each distinct key id whose signature verified.
type Signed struct {
	Digest  string
	Payload []byte
	Bundle  []byte
	Signers []string
}

// DigestOf is the digest of exact bytes as the contract writes it: sha256, a colon and 64 lowercase hex digits.
func DigestOf(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// PolicySummary is the trust policy in force as observed state reports it, counts alone.
type PolicySummary = egret.PolicySummary

// BuildState is the last source build as observed state reports it.
type BuildState = egret.BuildState

// LiveResult is the re-run of the made-up case copies and the attack fixtures from a built image, counts alone.
type LiveResult = egret.LiveResult

// PolicyStore keeps the trust policy history on the server's state volume. Current is the policy in force, and false
// before the first; Accepted finds a policy accepted at any time by its digest; Append adds the next accepted policy;
// History lists every accepted policy, oldest first. A store that cannot write answers state-not-writable.
type PolicyStore interface {
	Current() (Signed, bool, error)
	Accepted(digest string) (Signed, bool, error)
	Append(policy Signed) error
	History() ([]Signed, error)
}

// PolicyCheck checks the trust policy a verified desired state names before anything in it runs. A digest the server
// has not received is refused with policy-unknown; a digest and sequence that disagree with the stored chain are
// refused with policy-sequence-mismatch. It never fetches a policy from anywhere.
type PolicyCheck interface {
	Check(ctx context.Context, desired egret.DesiredState) error
}

// SourceEntry is one source archive the server holds: its digest, its size in bytes and when it was stored.
type SourceEntry struct {
	Digest    string
	SizeBytes int64
	StoredAt  time.Time
}

// SourceStore keeps the source archives sent to PUT /_baori/v1/sources/{source_digest}. Put streams the body through
// its digest and keeps it only when the digest matches; an interrupted upload leaves nothing.
type SourceStore interface {
	Has(digest string) bool
	Open(digest string) (io.ReadCloser, error)
	Put(ctx context.Context, digest string, bundle []byte, body io.Reader) error
	Remove(digest string) error
	List() ([]SourceEntry, error)
}

// BuildResult is what one server build made: the image it built, by digest, and the release it built it for.
type BuildResult struct {
	Image         string
	ReleaseDigest string
}

// Builder builds a signed release's source archive into an image in its own sandboxed builder container, and re-runs
// the made-up case copies and the attack fixtures from a built image with no network. A refusal is a builder code.
type Builder interface {
	Build(ctx context.Context, release Signed, source string) (BuildResult, error)
	Verify(ctx context.Context, image string) (LiveResult, error)
}

// Layout is what an image holds under /var/task, by path relative to it, so the projection can be derived again from
// the image that runs rather than from what the release claims.
type Layout struct {
	Files map[string][]byte
}

// LayoutReader reads /var/task of a built or pulled image.
type LayoutReader interface {
	Read(ctx context.Context, image string) (Layout, error)
}

// ReleaseGate admits the release a verified desired state names, with the exact bytes of its release bundle and of a
// production approval statement's bundle, both from the sync reply. A refusal is a release, approval or production
// code.
type ReleaseGate interface {
	Admit(ctx context.Context, desired egret.DesiredState, releaseBundle, approvalBundle []byte) error
}
