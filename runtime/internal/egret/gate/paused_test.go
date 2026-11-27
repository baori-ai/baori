package gate

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// @obligation UE-21
// TestUE21APausedKeyIsRefusedForProductionAtOnce proves a key listed as paused while its removal waits is refused for
// production with key-paused-removal whether it staged, co-signed or approved, and the same release passes with no
// paused key or another one.
func TestUE21APausedKeyIsRefusedForProductionAtOnce(t *testing.T) {
	for name, pick := range map[string]func(keyRing) testKey{
		"the co-signer": func(r keyRing) testKey { return r.b }, "the approver": func(r keyRing) testKey { return r.c },
		"the stager": func(r keyRing) testKey { return r.test }, "another key": func(r keyRing) testKey { return r.outside },
		"no key": func(keyRing) testKey { return testKey{} },
	} {
		w := newWorld(t, Production, nil)
		opts := w.gate.opts
		var listed []seams.PausedKey
		if key := pick(w.ring); key.entry.KeyID != "" {
			listed = []seams.PausedKey{{KeyID: string(key.entry.KeyID), FinalAt: w.now.Add(time.Hour)}}
		}
		opts.Paused = &seams.FakePausedKeys{Keys: listed}
		gate, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		w.gate = gate
		one := w.release(rel{sequence: 1})
		want := chain.CodeKeyPausedRemoval
		if name == "another key" || name == "no key" {
			want = admitted
		}
		wantCode(t, name, w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}}), want)
	}
}

// @obligation UE-21
// TestUE21ThePausedKeysSeamMayFail proves a seam that cannot answer stops production with its own error.
func TestUE21ThePausedKeysSeamMayFail(t *testing.T) {
	g := &Gate{opts: Options{Paused: failingPaused{}}}
	if err := g.PausedFromProduction(context.Background(), []string{"k"}); err == nil {
		t.Fatal("got production admitted though the pause list could not be read")
	}
	if err := (&Gate{}).PausedFromProduction(context.Background(), []string{"k"}); err != nil {
		t.Fatalf("got %v, want a gate with no pause list to check nothing", err)
	}
}

type failingPaused struct{}

func (failingPaused) Paused(context.Context) ([]seams.PausedKey, error) {
	return nil, errors.New("cannot read")
}

// @obligation UE-21
// TestUE21KindOfNamesWhoSigned proves a presence key is a person, a key without presence the test key, a CI identity
// CI, and a key the policy does not list no kind.
func TestUE21KindOfNamesWhoSigned(t *testing.T) {
	w := newWorld(t, Production, nil)
	id := func(k testKey) []string { return []string{string(k.entry.KeyID)} }
	for name, c := range map[string]struct {
		keys []string
		ci   bool
		want seams.SignerKind
	}{
		"a person":     {id(w.ring.a), false, seams.SignerPerson},
		"the test key": {id(w.ring.test), false, seams.SignerTestKey},
		"ci":           {nil, true, seams.SignerCI},
		"unknown":      {[]string{"sha256:none"}, false, ""},
		"both of them": {append(id(w.ring.test), id(w.ring.b)...), false, seams.SignerPerson},
	} {
		if got := KindOf(w.policy, c.keys, c.ci); got != c.want {
			t.Fatalf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
