package policy

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// @obligation UE-21
// TestUE21ADamagedRemovalRecordFailsLoudly proves a removal record that does not read stops the pause list, the
// cancel and the settle with an error that says the fix, and an offer whose record cannot be written is an error.
func TestUE21ADamagedRemovalRecordFailsLoudly(t *testing.T) {
	p := seedPair(t)
	if _, _, err := p.offer(t, p.first, without(p.ring.b, p.b2), p.ring.a, p.a2); err != nil {
		t.Fatal(err)
	}
	names, err := os.ReadDir(p.keeper.Store.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name.Name(), removalSuffix) {
			if err := os.WriteFile(filepath.Join(p.keeper.Store.dir, name.Name()), []byte("{"), fileMode); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := p.keeper.Paused(context.Background()); err == nil {
		t.Fatal("got a pause list read from a damaged record")
	}
	if p.keeper.RemovalsPending(context.Background()) != nil {
		t.Fatal("got a block from a damaged record")
	}
	if err := p.keeper.Settle(); err == nil {
		t.Fatal("got a settle over a damaged record")
	}
	if _, err := p.keeper.Cancel([]byte(`{}`)); err == nil {
		t.Fatal("got a cancel over a damaged record")
	}
}

// @obligation UE-21
// TestUE21ARecordThatCannotBeWrittenFailsTheOffer proves a removal whose record already exists with other bytes is an
// error, not a silent accept with no pause.
func TestUE21ARecordThatCannotBeWrittenFailsTheOffer(t *testing.T) {
	p := seedPair(t)
	next := nextOf(t, p.first, without(p.ring.b, p.b2))
	payload := payloadOf(t, next)
	name := nameOf(next.Sequence, chain.DigestOf(payload)) + removalSuffix
	if err := os.WriteFile(filepath.Join(p.keeper.Store.dir, name), []byte("{}"), fileMode); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.keeper.Offer(bundleOf(t, payload, p.ring.a, p.a2)); err == nil {
		t.Fatal("got a removal accepted with no record of its pause")
	}
}

// @obligation UE-21
// TestUE21ACancelNeedsAPolicy proves a cancel on a server with no policy is refused with its sentence.
func TestUE21ACancelNeedsAPolicy(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	keeper := &Keeper{Chain: newChain(t), Store: store, Audit: &chain.AuditLog{W: &bytes.Buffer{}}, Clock: time.Now}
	if _, err := keeper.Cancel([]byte(`{}`)); !errors.Is(err, ErrNoPolicy) {
		t.Fatalf("got %v, want ErrNoPolicy", err)
	}
	if err := keeper.Settle(); err != nil || keeper.RemovalsPending(context.Background()) != nil {
		t.Fatalf("got %v, want nothing to settle", err)
	}
}
