package egret_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
)

const production = "production"

const recordedBundle = "../../../packages/contract/conformance/signing/keyless/" +
	"sigstore-js-2.0.0-provenance.sigstore.json"

type rootClock struct{ now time.Time }

func (c rootClock) Now() time.Time                           { return c.now }
func (rootClock) Sleep(context.Context, time.Duration) error { return nil }

type ranAll struct{}

func (ranAll) Apply(egret.DesiredState) []egret.Report {
	return []egret.Report{{Action: egret.ActionReport, Code: egret.CodeApplied}}
}

func p256(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// rootFile builds a trusted root file over the shipped Sigstore root with a serial, an expiry and one signer.
func rootFile(t *testing.T, serial int64, expires time.Time, signer crypto.PublicKey) []byte {
	t.Helper()
	shipped, err := keyless.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(shipped.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(signer)
	if err != nil {
		t.Fatal(err)
	}
	file["serial"] = serial
	file["expires_at"] = expires.UTC().Format(time.RFC3339)
	file["signers"] = []map[string]string{{
		"keyid": "root-refresh", "scheme": string(dsse.SchemeECDSAP256SHA256),
		"public_key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
	}}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func sign(t *testing.T, key *ecdsa.PrivateKey, kid string, pt dsse.PayloadType, document any) string {
	t.Helper()
	signer, err := dsse.NewSigner(kid, dsse.SchemeECDSAP256SHA256, key)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := egret.SignDocument(signer, pt, document)
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

// @obligation AC-52
// AC-52: a connector holding a trusted root syncs a desired state referencing a newer signed trusted-root document by
// digest: the newer root is accepted and its serial persisted. A connector whose root has expired with no refresh
// verifies a keyless document and fails closed with trusted-root-expired.
func TestRootRefreshThroughC9(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	refreshKey, doc := p256(t), p256(t)
	current, newer := loadRoot(t, 5, now, refreshKey), loadRoot(t, 6, now, refreshKey)
	store := &egret.MemoryStore{}
	_ = store.Save(egret.State{Trust: egret.Confirmed})
	pipeline := &apply.Pipeline{
		Pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{"egret-1": doc.Public()}), Store: store,
		Executor: ranAll{}, Clock: rootClock{now: now}, Root: current, Environment: production,
	}
	desired := func(seq int64, ref egret.RootRef) string { return desiredWithRoot(t, doc, now, seq, ref) }
	ref := egret.RootRef{Serial: newer.Serial(), ExpiresAt: newer.ExpiresAt().Format(time.RFC3339), Digest: newer.Digest()}
	offer := sign(t, refreshKey, "root-refresh", dsse.PayloadTypeC9TrustedRoot, egret.TrustedRootDocument{
		TrustedRoot: base64.StdEncoding.EncodeToString(newer.Bytes()),
		Freshness:   egret.NewFreshness(now, 10*time.Minute, 1), ContractVersion: egret.ContractVersion,
	})
	wrongDigest := ref
	wrongDigest.Digest = current.Digest()
	for name, reply := range map[string]egret.Reply{
		"a newer root referenced but not offered":       {Desired: desired(1, ref)},
		"a root not signed under the root in force":     {Desired: desired(2, ref), TrustedRoot: forgedOffer(t, newer, now)},
		"a root whose digest is not the referenced one": {Desired: desired(3, wrongDigest), TrustedRoot: offer},
	} {
		if outcomes := pipeline.Apply(context.Background(), reply); outcomes[0].Code != string(dsse.CodeTrustedRootOlder) {
			t.Fatalf("%s: got %+v, want trusted-root-older", name, outcomes)
		}
	}
	outcomes := pipeline.Apply(context.Background(), egret.Reply{Desired: desired(4, ref), TrustedRoot: offer})
	if outcomes[0].Code != apply.CodeApplied {
		t.Fatalf("got %+v for the newer root offered, want applied", outcomes)
	}
	state, _ := store.Load()
	if inForce := pipeline.InForce(state); inForce == nil || inForce.Serial() != 6 {
		t.Fatalf("the newer root's serial was not persisted: %v", inForce)
	}
	expired := expiredRootFailsClosed(t, now, refreshKey)
	stale := &apply.Pipeline{Store: store, Root: expired}
	if pick := stale.InForce(state); pick.Serial() != 7 {
		t.Fatalf("a shipped root with a higher serial did not take over: %d", pick.Serial())
	}
}

func forgedOffer(t *testing.T, newer *keyless.TrustedRoot, now time.Time) string {
	t.Helper()
	return sign(t, p256(t), "root-refresh", dsse.PayloadTypeC9TrustedRoot, egret.TrustedRootDocument{
		TrustedRoot: base64.StdEncoding.EncodeToString(newer.Bytes()),
		Freshness:   egret.NewFreshness(now, 10*time.Minute, 1), ContractVersion: egret.ContractVersion,
	})
}

// expiredRootFailsClosed checks a recorded keyless bundle under an expired root with no refresh: trusted-root-expired.
func expiredRootFailsClosed(t *testing.T, now time.Time, refreshKey *ecdsa.PrivateKey) *keyless.TrustedRoot {
	t.Helper()
	expired, err := keyless.LoadTrustedRoot(rootFile(t, 7, now.Add(-time.Hour), refreshKey.Public()))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := os.ReadFile(recordedBundle)
	if err != nil {
		t.Fatal(err)
	}
	verifier := keyless.NewVerifier(expired, keyless.Identity{}, func() time.Time { return now })
	_, err = verifier.Verify(bundle, "application/vnd.in-toto+json")
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) || refusal.Code != dsse.CodeTrustedRootExpired {
		t.Fatalf("got %v for a keyless document under an expired root, want trusted-root-expired", err)
	}
	return expired
}

// loadRoot reads a root file with a serial, expiring a year and a serial's days after now, naming the refresh key.
func loadRoot(t *testing.T, serial int64, now time.Time, refreshKey *ecdsa.PrivateKey) *keyless.TrustedRoot {
	t.Helper()
	root, err := keyless.LoadTrustedRoot(rootFile(t, serial, now.Add(time.Duration(360+serial)*24*time.Hour),
		refreshKey.Public()))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func desiredWithRoot(t *testing.T, doc *ecdsa.PrivateKey, now time.Time, seq int64, ref egret.RootRef) string {
	t.Helper()
	return sign(t, doc, "egret-1", dsse.PayloadTypeC9DesiredState, egret.DesiredState{
		Environment: production, TrustedRootRef: ref, Actions: []egret.Action{egret.ActionReport},
		Freshness: egret.NewFreshness(now, 10*time.Minute, seq), ContractVersion: egret.ContractVersion,
	})
}

// @obligation AC-27
// AC-27: a saved trusted root that no longer reads never falls back to the shipped root: the root in force is nil and
// every desired state is refused with trusted-root-unreadable, whose sentence says the fix, and the bytes stay saved.
func TestUnreadableSavedRootFailsClosed(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	refreshKey, doc := p256(t), p256(t)
	shipped := loadRoot(t, 5, now, refreshKey)
	store := &egret.MemoryStore{}
	broken := []byte(`{"serial":9,"not":"a trusted root"`)
	_ = store.Save(egret.State{Trust: egret.Confirmed, TrustedRoot: broken})
	recorder := &rootRecorder{}
	pipeline := &apply.Pipeline{
		Pinned: egret.NewPinned(nil, map[string]crypto.PublicKey{"egret-1": doc.Public()}), Store: store,
		Executor: ranAll{}, Clock: rootClock{now: now}, Root: shipped, Environment: production, Record: recorder,
	}
	state, _ := store.Load()
	if root := pipeline.InForce(state); root != nil {
		t.Fatalf("an unreadable saved root fell back to a root with serial %d, want none in force", root.Serial())
	}
	ref := egret.RootRef{
		Serial: shipped.Serial(), ExpiresAt: shipped.ExpiresAt().Format(time.RFC3339), Digest: shipped.Digest(),
	}
	outcomes := pipeline.Apply(context.Background(), egret.Reply{Desired: desiredWithRoot(t, doc, now, 1, ref)})
	if len(outcomes) != 1 || outcomes[0].Code != egret.ErrRootUnreadable.Code {
		t.Fatalf("got %+v, want trusted-root-unreadable", outcomes)
	}
	if recorder.class != apply.ClassSignature || recorder.code != egret.ErrRootUnreadable.Code {
		t.Fatalf("recorded %s/%s, want signature/trusted-root-unreadable", recorder.class, recorder.code)
	}
	if after, _ := store.Load(); string(after.TrustedRoot) != string(broken) || after.Held.DesiredSeq != 0 {
		t.Fatalf("a refused desired state changed the saved state: %+v", after)
	}
	sentence := egret.ErrRootUnreadable.Sentence()
	if !strings.Contains(sentence, "restore the connector's state file") || !strings.Contains(sentence, "enrol") {
		t.Fatalf("the sentence does not say the fix: %q", sentence)
	}
}

type rootRecorder struct{ class, code string }

func (r *rootRecorder) Refused(class, code string) { r.class, r.code = class, code }
