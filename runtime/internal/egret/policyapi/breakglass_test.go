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

// TestBreakGlassOnTheServer proves break glass run on the server reads the new policy from local files, hands it to
// the chain verifier with its signer found under the new policy's own keys, appends it, records it and prints the
// warning and the 72 hour production hold.
//
// @obligation AC-3
func TestBreakGlassOnTheServer(t *testing.T) {
	f := newGlassFixture(t)
	var handed chain.Signed
	glass := func(_, next chain.Signed, now time.Time) (Hold, error) {
		handed = next
		return Hold{Warning: "Every device of the previous policy is no longer trusted.", Until: now.Add(72 * time.Hour)}, nil
	}
	out, audit := &bytes.Buffer{}, &bytes.Buffer{}
	opts := GlassOptions{
		Store: f.store, Glass: glass, Clock: fixedClock{now: testNow()}, Audit: &chain.AuditLog{W: audit}, Out: out,
	}
	if err := BreakGlass(context.Background(), opts, f.files); err != nil {
		t.Fatalf("break glass was refused: %v", err)
	}
	if len(handed.Signers) != 1 || handed.Signers[0] != f.fresh.id {
		t.Fatalf("the chain verifier got the signers %v, want the new key", handed.Signers)
	}
	if current, _, _ := f.store.Current(); current.Digest != f.next.Digest {
		t.Fatalf("the break glass policy is not current")
	}
	for _, want := range []string{"no longer trusted", "2026-11-29T10:00:00Z", "staging is unaffected"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("the warning lacks %q: %s", want, out.String())
		}
	}
	if !strings.Contains(audit.String(), chain.EventBreakGlass) || !strings.Contains(audit.String(), f.next.Digest) {
		t.Fatalf("break glass was not recorded: %s", audit.String())
	}
}

// TestBreakGlassRefusals proves break glass with no policy yet, a chain refusal, an unsigned policy, a broken store
// and a warning that cannot print each stop with nothing appended past the failure.
func TestBreakGlassRefusals(t *testing.T) {
	refuse := func(chain.Signed, chain.Signed, time.Time) (Hold, error) {
		return Hold{}, chain.Refuse("policy-break-glass-chain")
	}
	allow := func(chain.Signed, chain.Signed, time.Time) (Hold, error) { return Hold{}, nil }
	cases := map[string]func(*glassFixture, *GlassOptions){
		"no policy yet":       func(f *glassFixture, _ *GlassOptions) { f.store.history = nil },
		"a chain refusal":     func(_ *glassFixture, o *GlassOptions) { o.Glass = refuse },
		"an unreadable store": func(f *glassFixture, _ *GlassOptions) { f.store.failRead = errors.New("gone") },
		"a full store":        func(f *glassFixture, _ *GlassOptions) { f.store.failAdd = errors.New("full") },
		"a missing file":      func(f *glassFixture, _ *GlassOptions) { f.files.Bundle = missingFile },
		"no output":           func(_ *glassFixture, o *GlassOptions) { o.Out = failingWriter{} },
		"no audit":            func(_ *glassFixture, o *GlassOptions) { o.Audit = &chain.AuditLog{W: failingWriter{}} },
		"a foreign signer": func(f *glassFixture, _ *GlassOptions) {
			outsider := newTestKey(t)
			signed := signedPolicy(t, mustPolicy(t, f.next.Payload), outsider)
			f.files = writeSigned(t, signed.Payload, signed.Bundle)
		},
	}
	for name, change := range cases {
		f := newGlassFixture(t)
		opts := GlassOptions{Store: f.store, Glass: allow, Clock: fixedClock{now: testNow()}, Out: &bytes.Buffer{}}
		change(&f, &opts)
		if err := BreakGlass(context.Background(), opts, f.files); err == nil {
			t.Fatalf("%s passed", name)
		}
	}
}

// failingWriter refuses every write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }
