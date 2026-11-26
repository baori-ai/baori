package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

const september = "2026-09-01T10:00:00Z"

type world struct {
	t       *testing.T
	ring    keyRing
	policy  contract.TrustPolicy
	store   *memStore
	ledger  *Ledger
	builder *fakeBuilder
	layout  *fakeLayout
	audit   *bytes.Buffer
	now     time.Time
	hold    error
	gate    *Gate
}

func newWorld(t *testing.T, environment string, change func(*contract.TrustPolicy)) *world {
	t.Helper()
	ring := newRing(t)
	policy := basePolicy(ring)
	if change != nil {
		change(&policy)
	}
	w := &world{
		t: t, ring: ring, policy: policy, store: &memStore{history: []chain.Signed{signedPolicy(t, policy)}},
		builder: &fakeBuilder{}, layout: emptyLayout(), audit: &bytes.Buffer{}, now: at(t, september),
	}
	ledger, err := OpenLedger(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w.ledger = ledger
	w.gate, err = New(Options{
		Application: application, Environment: environment, Policies: w.store, Pins: w.store, Builder: w.builder,
		Layout: w.layout, Ledger: ledger, Hold: func() error { return w.hold }, Audit: &chain.AuditLog{W: w.audit},
		Clock: func() time.Time { return w.now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) currentDigest() string {
	return w.store.history[len(w.store.history)-1].Digest
}

type rel struct {
	sequence   int64
	previous   string
	policy     string
	project    string
	authors    *contract.ReleaseSourceAuthors
	projection string
	noTargets  bool
	noSource   bool
}

func (w *world) release(r rel) []byte {
	w.t.Helper()
	doc := map[string]any{
		"schema_version": "1.1.0", "doc_type": "baori.release", "release_id": "R-01M8A4ZK3V9Q7W2X5Y6B8C1D0E",
		"sequence": max(r.sequence, 1), "previous": nil, "created_at": "2026-08-31T10:00:00Z",
		"project": map[string]any{"id": or(r.project, application), "name": "refund-helper"},
		"source": map[string]any{
			"commit": "54f0a084805c20daeb19c7e25dc0f87b714faae2", "dirty": false, "authors": r.authors,
		},
		"trust_policy": or(r.policy, w.currentDigest()),
		"projection":   json.RawMessage(or(r.projection, `{"agents":[]}`)),
	}
	if r.previous != "" {
		doc["previous"] = r.previous
	}
	if !r.noTargets {
		doc["targets"] = []any{map[string]any{"platform": "linux/amd64", "image": map[string]any{
			"registry": "registry.example", "repository": "acme/refund", "digest": imageA,
		}}}
	}
	if !r.noSource {
		doc["source_build"] = map[string]any{"digest": sourceA, "platform": "linux/amd64"}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		w.t.Fatal(err)
	}
	return raw
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func desiredOf(environment string, payload, bundle []byte, image string) egret.DesiredState {
	return egret.DesiredState{
		Environment: environment, ReleaseDigest: chain.DigestOf(payload), ImageDigest: image,
		SigstoreBundleRef: egret.BundleRef{Digest: chain.DigestOf(bundle), MediaType: dsse.BundleMediaType},
	}
}

func (w *world) admit(payload []byte, image string, approval []byte, signers ...testKey) error {
	w.t.Helper()
	bundle := bundleOf(w.t, dsse.PayloadTypeRelease, payload, signers...)
	return w.gate.Admit(context.Background(), desiredOf(w.gate.opts.Environment, payload, bundle, image), bundle,
		approval)
}

type statement struct {
	sequence    int64
	issued      string
	application string
	environment string
	policy      string
	releases    []string
}

func (w *world) approval(s statement, signers ...testKey) []byte {
	w.t.Helper()
	raw, err := json.Marshal(map[string]any{
		"schema_version": "1.0.0", "doc_type": approvalDocType, "application": or(s.application, application),
		"environment": or(s.environment, Production), "sequence": s.sequence, "issued_at": or(s.issued, september),
		"policy_digest": or(s.policy, w.currentDigest()), "releases": s.releases,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return bundleOf(w.t, dsse.PayloadTypeApprovalStatement, raw, signers...)
}

func wantCode(t *testing.T, name string, err error, want string) {
	t.Helper()
	if got := codeOfErr(err); got != want {
		t.Fatalf("%s: got %s, want %s", name, got, want)
	}
}
