package gate

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/policy"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// errIncomplete marks options that lack a seam the gate cannot run without.
var errIncomplete = errors.New("the release gate needs the application, the environment, the policy store, " +
	"the ledger and a clock; bind each in the connector wiring")

// Options are what the gate is bound to: this connector's own application and environment, the policy store, the
// policy pins of each release sequence (policy.Store), the server builder and the image layout reader, the gate's
// ledger, the break glass hold (policy.Keeper.Hold), the keyless verifier factory (KeylessUnder), the audit log and the
// connector's own clock. Pins, Builder, Layout, Hold, Keyless and Audit may be nil: a release naming an earlier policy
// is then refused, a source target is refused, every projection differs, no hold applies, no keyless CI identity
// verifies and nothing is audited.
type Options struct {
	Application string
	Environment string
	Policies    chain.PolicyStore
	Pins        Pins
	Builder     chain.Builder
	Layout      chain.LayoutReader
	Ledger      *Ledger
	Hold        func() error
	Keyless     func(keyless.Identity) Keyless
	Audit       *chain.AuditLog
	Clock       func() time.Time
	GoLive      seams.GoLiveConfirmations
	Paused      seams.PausedKeys
	Now         seams.Now
}

// Pins keeps the policy each release sequence of an environment was first admitted under (rule 4), as policy.Store
// does: Admits reports whether a release may name a policy, the current one or the one its sequence is pinned to, and
// Pin records the policy a sequence is admitted under, policy.ErrPinned when it was pinned to another.
type Pins interface {
	Admits(environment string, sequence int64, named string) (bool, error)
	Pin(environment string, sequence int64, digest string) error
}

// Gate is the release gate (chain.ReleaseGate) of one connector.
type Gate struct {
	opts    Options
	chain   *policy.Chain
	checker *contract.Checker
	mu      sync.Mutex
	audited map[string]string
}

// New compiles the schemas the gate checks with and returns the gate.
func New(opts Options) (*Gate, error) {
	if opts.Application == "" || opts.Environment == "" || opts.Policies == nil || opts.Ledger == nil ||
		opts.Clock == nil {
		return nil, errIncomplete
	}
	policies, err := policy.New()
	if err != nil {
		return nil, err
	}
	checker, err := contract.New(contract.Writer)
	if err != nil {
		return nil, fmt.Errorf("compiling the approval-statement schema: %w", err)
	}
	return &Gate{opts: opts, chain: policies, checker: checker, audited: map[string]string{}}, nil
}

// Admit admits the release a verified desired state names, with the exact bytes of its release bundle and of the
// production approval statement's bundle from the sync reply. A refusal is a chain.Refuse with its release, approval,
// production or builder code and is audited as a refused release, once while the same release keeps the same code.
// An error with no code is tried again on the next sync.
func (g *Gate) Admit(ctx context.Context, desired egret.DesiredState, releaseBundle, approvalBundle []byte) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	err := g.admit(ctx, desired, admission{release: releaseBundle, approval: approvalBundle})
	if code := codeOf(err); code != "" {
		g.audit(chain.AuditRecord{
			At: g.opts.Clock(), Event: chain.EventReleaseRefused, Code: code, Digest: desired.ReleaseDigest,
		})
	}
	return err
}

// policyNamed refuses a desired state whose trust policy is not the one its release is verified under, the policy
// the release names or else the current one (release-digest-mismatch).
func policyNamed(desired egret.DesiredState, rel releaseDoc, pols policies) error {
	named := pols.current.Signed.Digest
	if rel.doc.TrustPolicy != nil {
		named = string(*rel.doc.TrustPolicy)
	}
	if desired.TrustPolicy.Digest != "" && desired.TrustPolicy.Digest != named {
		return chain.Refuse(CodeDigestMismatch)
	}
	return nil
}

// admission is the two bundles of a sync reply.
type admission struct {
	release  []byte
	approval []byte
}

func (g *Gate) admit(ctx context.Context, desired egret.DesiredState, in admission) error {
	if desired.Environment != g.opts.Environment {
		return chain.Refuse(CodeWrongEnvironment)
	}
	rel, err := readRelease(desired, in.release)
	if err != nil {
		return err
	}
	pols, err := g.policiesOf(rel.doc)
	if err != nil {
		return err
	}
	if err := policyNamed(desired, rel, pols); err != nil {
		return err
	}
	if string(rel.doc.Project.ID) != g.opts.Application {
		return chain.Refuse(CodeWrongEnvironment)
	}
	rec := g.opts.Ledger.load()
	next, err := g.allowed(ctx, productionInput{rel: rel, pols: pols, approval: in.approval, rec: rec})
	if err != nil {
		g.pending(err, rel, desired)
		return err
	}
	if err := g.pin(rel, pols); err != nil {
		return err
	}
	admitted, live, err := g.run(ctx, desired, rel)
	if err != nil {
		return err
	}
	admitted.ProductionApproved = g.opts.Environment == Production
	admitted.Signer = g.signerKind(rel, pols)
	next = next.with(admitted)
	if live != nil {
		next.Live = live
	}
	return g.opts.Ledger.commit(next)
}

// pin records the policy the release is admitted under for its sequence, so a later release of the same sequence
// cannot name another policy. A sequence already pinned to another policy is release-sequence-older.
func (g *Gate) pin(rel releaseDoc, pols policies) error {
	if g.opts.Pins == nil {
		return nil
	}
	err := g.opts.Pins.Pin(g.opts.Environment, rel.doc.Sequence, pols.digest)
	if errors.Is(err, policy.ErrPinned) {
		return chain.Refuse(CodeSequenceOlder)
	}
	if err != nil {
		return fmt.Errorf("pinning the policy of release sequence %d: %w", rel.doc.Sequence, err)
	}
	return nil
}

// allowed runs the production or the staging checks and gives the ledger record once the release runs.
func (g *Gate) allowed(ctx context.Context, in productionInput) (record, error) {
	next := cloneRecord(in.rec)
	if g.opts.Environment == Production {
		approved, err := g.productionChecks(ctx, in)
		if err != nil {
			return record{}, err
		}
		next.Production = approved.train
		return next, nil
	}
	if _, err := g.staging(in.rel, in.pols, in.rec); err != nil {
		return record{}, err
	}
	next.LastSequence, next.LastDigest = in.rel.doc.Sequence, chain.DigestOf(in.rel.payload)
	next.PolicySequence = in.pols.named.Sequence
	return next, nil
}

// audit writes one audit record when the gate has an audit log. A refusal the same event gave last time, with the
// same code and digest, is not written again, so a release tried on every sync leaves one record. A record that cannot
// be written is dropped: the refusal or acceptance it records stands either way.
func (g *Gate) audit(record chain.AuditRecord) {
	if g.opts.Audit == nil {
		return
	}
	key := record.Code + " " + record.Digest + " " + record.KeyID
	if record.Code != "" && g.audited[record.Event] == key {
		return
	}
	g.audited[record.Event] = key
	_ = g.opts.Audit.Record(record)
}
