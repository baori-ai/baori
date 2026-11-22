package frontdesk

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	desk "github.com/baori-ai/baori/runtime/internal/store/frontdesk"
)

// @obligation AC-11
// TestAnExpiredRowTheSweepHasNotRemovedReadsAsAbsent keeps a row in the table past its ends time, as DynamoDB's sweep
// lag does: Get reads nothing, an only-if-absent put writes over it and an increment starts again, while the row stays
// until it is replaced.
func TestAnExpiredRowTheSweepHasNotRemovedReadsAsAbsent(t *testing.T) {
	fake, client := newFake(t)
	clock := time.Unix(1_000, 0)
	d := &Desk{Client: client, Table: "t", Now: func() time.Time { return clock }}
	card := desk.Key{Tenant: "acme", Kind: desk.StatusCard, Name: "run-1"}
	counter := desk.Key{Tenant: "acme", Kind: desk.RateLimit, Name: "window"}
	ends := clock.Add(time.Minute)
	writeAndCount(t, d, card, counter, ends)
	clock = ends
	if _, found, err := d.Get(context.Background(), card); err != nil || found {
		t.Fatalf("an expired card reads found=%v %v, want absent", found, err)
	}
	if held := fake.rows[rowKey(keyOf(card))]; held == nil {
		t.Fatal("the expired row is gone, so the check proves nothing about the sweep lag")
	}
	writtenOverAndRestarted(t, d, card, counter, ends.Add(time.Minute))
}

func writeAndCount(t *testing.T, d *Desk, card, counter desk.Key, ends time.Time) {
	t.Helper()
	ctx := context.Background()
	if _, err := d.Put(ctx, desk.Put{Item: desk.Item{Key: card, Value: []byte(`"old"`), ExpiresAt: ends}}); err != nil {
		t.Fatalf("writing the card: %v", err)
	}
	if count, err := d.Increment(ctx, counter, 5, ends); err != nil || count != 5 {
		t.Fatalf("counting gave %d %v", count, err)
	}
}

func writtenOverAndRestarted(t *testing.T, d *Desk, card, counter desk.Key, later time.Time) {
	t.Helper()
	ctx := context.Background()
	put := desk.Put{OnlyIfAbsent: true, Item: desk.Item{Key: card, Value: []byte(`"new"`), ExpiresAt: later}}
	if outcome, err := d.Put(ctx, put); err != nil || outcome != desk.Written {
		t.Fatalf("an only-if-absent put over an expired row gave %s %v, want written", outcome, err)
	}
	if count, err := d.Increment(ctx, counter, 1, later); err != nil || count != 1 {
		t.Fatalf("an increment over an expired count gave %d %v, want it started again at 1", count, err)
	}
}

// @obligation AC-11
// @obligation AC-13
// TestTheEmulatorProofsOfTheDeskArePinned pins the layer 2 proofs that run under dockerproofs against the DynamoDB
// emulator: expired but unswept items read as absent, and two tenants never meet on one table.
func TestTheEmulatorProofsOfTheDeskArePinned(t *testing.T) {
	proof, err := os.ReadFile("frontdesk_dockerproofs_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"//go:build dockerproofs", "func TestExpiredButUnsweptItemsAreAbsent(", "func TestTenantsNeverMeetOnTheDynamoDesk(",
		"@obligation AC-11", "@obligation AC-13",
	} {
		if !strings.Contains(string(proof), want) {
			t.Errorf("the emulator proof no longer holds %q", want)
		}
	}
}
