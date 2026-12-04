package main

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation AC-74
// TestStateNotWritable proves a state volume the connector cannot write stops it at start with state-not-writable
// and a sentence naming the folder and the fix.
func TestStateNotWritable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(dir, 0o500); err != nil {
		t.Fatalf("making the folder: %v", err)
	}
	w := wiring{ctx: t.Context(), clock: chainClock{}, log: &bytes.Buffer{}, listen: listenTCP}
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
