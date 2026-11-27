package egret_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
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
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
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
// AC-52: a desired state referencing a newer trusted root runs only once that root is in force: before, it is
// refused with trusted-root-older; once the trusted-root road installed it, the run goes live and the root's serial is
// persisted. A connector whose root has expired with no newer one verifies a keyless document and fails closed with
// trusted-root-expired.
func TestRootRefreshThroughTheRoad(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	refreshKey, doc := p256(t), p256(t)
	current, newer := loadRoot(t, 5, now, refreshKey), loadRoot(t, 6, now, refreshKey)
	store := &egret.MemoryStore{}
	pipeline := &apply.Pipeline{
		Store: store, Executor: ranAll{}, Clock: rootClock{now: now}, Root: current, Environment: production,
	}
	ref := egret.RootRef{Serial: newer.Serial(), ExpiresAt: newer.ExpiresAt().Format(time.RFC3339), Digest: newer.Digest()}
	run := func(seq int64) seams.Outcome {
		return pipeline.Desired().Run(context.Background(), uploadWithRoot(t, doc, now, seq, ref))
	}
	if got := run(1); got.Code != string(dsse.CodeTrustedRootOlder) {
		t.Fatalf("got %+v before the newer root is sent, want trusted-root-older", got)
	}
	if err := pipeline.InstallRoot(newer.Bytes()); err != nil {
		t.Fatal(err)
	}
	if got := run(2); got.Stage != seams.StageLive {
		t.Fatalf("got %+v once the newer root is in force, want live", got)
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

// uploadWithRoot is a desired upload of production referencing a trusted root, as the road hands it on.
func uploadWithRoot(t *testing.T, doc *ecdsa.PrivateKey, now time.Time, seq int64,
	ref egret.RootRef,
) seams.DesiredUpload {
	t.Helper()
	desired := egret.DesiredState{
		Environment: production, TrustedRootRef: ref, Actions: []egret.Action{egret.ActionReport},
		Freshness: egret.NewFreshness(now, 10*time.Minute, seq), ContractVersion: egret.ContractVersion,
	}
	envelope := sign(t, doc, "laptop", dsse.PayloadTypeC9DesiredState, desired)
	return seams.DesiredUpload{Environment: production, Envelope: []byte(envelope), Desired: desired}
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
	outcome := pipeline.Desired().Run(context.Background(), uploadWithRoot(t, doc, now, 1, ref))
	if outcome.Code != egret.ErrRootUnreadable.Code {
		t.Fatalf("got %+v, want trusted-root-unreadable", outcome)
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
