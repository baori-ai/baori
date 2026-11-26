package main

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-71
// @obligation AC-39
// TestSendThenApply proves through the real wiring that a desired state naming a policy this server lacks is refused
// with policy-unknown and counted once, and the same desired state passes the policy check at the next sync once the
// policy is PUT straight to the server, with no other step: it goes on to the release gate.
func TestSendThenApply(t *testing.T) {
	one, two, doc := newSigningKey(t), newSigningKey(t), newComposeKey(t)
	der, _ := x509.MarshalPKIXPublicKey(doc.Public())
	store := &egret.MemoryStore{}
	_ = store.Save(egret.State{Trust: egret.Confirmed})
	first := signed(t, policyWith(1, "", one, two), one)
	c := wireChainWith(t, first, map[string]string{docSetting: base64.StdEncoding.EncodeToString(der)}, store)
	if err := c.parts.FirstPolicy(t.Context()); err != nil {
		t.Fatalf("installing the first policy: %v", err)
	}
	next := signed(t, policyWith(2, first.Digest, one, two), one)
	signer, _ := dsse.NewSigner(defaultKid, dsse.SchemeECDSAP256SHA256, doc)
	envelope, err := egret.SignDocument(signer, dsse.PayloadTypeC9DesiredState, egret.DesiredState{
		Environment: stagingEnv, ConfigVersion: "c1", ContractVersion: egret.ContractVersion,
		TrustPolicy: egret.TrustPolicyRef{Digest: next.Digest, Sequence: 2},
		Freshness:   egret.NewFreshness(chainClock{}.Now().Add(-time.Minute), 30*time.Minute, 1),
	})
	if err != nil {
		t.Fatalf("signing the desired state: %v", err)
	}
	reply := egret.Reply{Desired: string(envelope), ContractVersion: egret.ContractVersion}
	for range 2 {
		c.parts.Apply(t.Context(), reply)
	}
	waiting := c.observe(t)
	if waiting.Refusals.Policy != 1 || waiting.LastRefusal == nil || waiting.LastRefusal.Code != chain.CodePolicyUnknown {
		t.Fatalf("the unknown policy was not refused once with policy-unknown: %+v", waiting)
	}
	if status := c.put(t, next); status != http.StatusCreated {
		t.Fatalf("sending the policy answered %d", status)
	}
	c.parts.Apply(t.Context(), reply)
	after := c.observe(t)
	if after.Refusals.Policy != 1 || after.Refusals.Release != 1 {
		t.Fatalf("the same desired state did not pass the policy check after the send: %+v", after.Refusals)
	}
}

func (c wiredChain) observe(t *testing.T) egret.ObservedState {
	t.Helper()
	return c.parts.Observe(t.Context(), egret.ObservedState{Health: egret.HealthOK}, time.Time{})
}

// @obligation AC-74
// TestStateNotWritable proves a state volume the connector cannot write stops it at start with state-not-writable
// and a sentence naming the folder and the fix.
func TestStateNotWritable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o500); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	w := wiring{clock: chainClock{}, log: &bytes.Buffer{}, listen: listenTCP}
	env := envFrom(map[string]string{dirSetting: dir, docSetting: pkixKey(t, nil)})
	_, err := w.wire(egret.Settings{Env: env, Store: &egret.MemoryStore{}})
	if err == nil || codeOf(err) != chain.CodeStateNotWritable || !strings.Contains(err.Error(), dir) ||
		!strings.Contains(err.Error(), "BAORI_CONNECTOR_DIR") {
		t.Fatalf("an unwritable state volume gave %v", err)
	}
}

// @obligation AC-73
// TestContentAddressed proves the wired stores are content-addressed: a policy whose digest differs from its path
// and a source whose body differs from its digest are refused and store nothing, and a second write of a digest
// already held is a no-op.
func TestContentAddressed(t *testing.T) {
	one, two := newSigningKey(t), newSigningKey(t)
	c, parts := installed(t, one, two)
	current, _, _ := parts.current()
	next := signed(t, policyWith(2, current.Signed.Digest, one, two), one)
	moved := next
	moved.Digest = "sha256:" + strings.Repeat("cd", 32)
	before := c.folder(t)
	if status := c.put(t, moved); status != http.StatusBadRequest || len(c.folder(t)) != len(before) {
		t.Fatalf("a policy under another digest answered %d or was stored", status)
	}
	if c.put(t, next) != http.StatusCreated || c.put(t, next) != http.StatusOK {
		t.Fatal("the policy was not stored once and then taken as held")
	}
	body := []byte("source archive")
	digest := chain.DigestOf(body)
	if parts.sources.Put(t.Context(), digest, []byte("{}"), strings.NewReader("other bytes")) == nil ||
		parts.sources.Has(digest) {
		t.Fatal("a source whose body differs from its digest was stored")
	}
	for range 2 {
		if err := parts.sources.Put(t.Context(), digest, []byte("{}"), bytes.NewReader(body)); err != nil {
			t.Fatalf("storing the source: %v", err)
		}
	}
	if err := parts.sources.Put(t.Context(), digest, []byte("{}"), strings.NewReader("ignored")); err != nil {
		t.Fatalf("a second write of a held digest was not a no-op: %v", err)
	}
}
