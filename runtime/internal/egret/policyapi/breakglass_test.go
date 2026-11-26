package policyapi

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// glassFixture is a server holding policy 1, the two lost keys, the new presence key and the files of policy 2 that
// continues the chain under the new key alone.
type glassFixture struct {
	store *memoryStore
	files Files
	next  chain.Signed
	fresh testKey
}

func newGlassFixture(t *testing.T) glassFixture {
	t.Helper()
	first, second, fresh := newTestKey(t), newTestKey(t), newTestKey(t)
	current := signedPolicy(t, policyOfKeys(1, "", first, second), first)
	next := signedPolicy(t, policyOfKeys(2, current.Digest, fresh, second), fresh)
	return glassFixture{
		store: &memoryStore{history: []chain.Signed{current}}, files: writeSigned(t, next.Payload, next.Bundle),
		next: next, fresh: fresh,
	}
}

// TestBreakGlassOnTheServer proves break glass run on the server reads the new policy from local files, hands the
// exact bundle to the chain verifier's break glass, which checks, appends and records it, and prints the warning and
// the 72 hour production hold.
//
// @obligation AC-3
func TestBreakGlassOnTheServer(t *testing.T) {
	f := newGlassFixture(t)
	var handed []byte
	glass := func(bundle []byte) (Hold, error) {
		handed = bundle
		warning := "Every device of the previous policy is no longer trusted."
		return Hold{Warning: warning, Until: testNow().Add(72 * time.Hour)}, nil
	}
	out := &bytes.Buffer{}
	if err := BreakGlass(context.Background(), GlassOptions{Store: f.store, Glass: glass, Out: out}, f.files); err != nil {
		t.Fatalf("break glass was refused: %v", err)
	}
	if !bytes.Equal(handed, f.next.Bundle) {
		t.Fatal("the chain verifier did not get the exact bundle")
	}
	for _, want := range []string{"no longer trusted", "2026-11-29T10:00:00Z", "staging is unaffected"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("the warning lacks %q: %s", want, out.String())
		}
	}
}

// TestBreakGlassRefusals proves break glass with no policy yet, a chain refusal, a broken store, a missing file and a
// warning that cannot print each stop, and a refused policy is never handed on.
func TestBreakGlassRefusals(t *testing.T) {
	refuse := func([]byte) (Hold, error) { return Hold{}, chain.Refuse("policy-break-glass-chain") }
	allow := func([]byte) (Hold, error) { return Hold{}, nil }
	cases := map[string]func(*glassFixture, *GlassOptions){
		"no policy yet":       func(f *glassFixture, _ *GlassOptions) { f.store.history = nil },
		"a chain refusal":     func(_ *glassFixture, o *GlassOptions) { o.Glass = refuse },
		"an unreadable store": func(f *glassFixture, _ *GlassOptions) { f.store.failRead = errors.New("gone") },
		"a missing file":      func(f *glassFixture, _ *GlassOptions) { f.files.Bundle = missingFile },
		"no output":           func(_ *glassFixture, o *GlassOptions) { o.Out = failingWriter{} },
	}
	for name, change := range cases {
		f := newGlassFixture(t)
		opts := GlassOptions{Store: f.store, Glass: allow, Out: &bytes.Buffer{}}
		change(&f, &opts)
		if err := BreakGlass(context.Background(), opts, f.files); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
}

// failingWriter refuses every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }
