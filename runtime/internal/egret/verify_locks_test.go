package egret

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/lockset"
)

// @obligation AC-66
// TestAC66APinnedGenerationVerifiesADocumentUnderBothLocks proves a pinned set built from Egret's key records verifies
// a document signed by the whole generation, names its signer by the ECDSA lock, rotates a whole generation, and
// refuses an empty or unreadable record list.
func TestAC66APinnedGenerationVerifiesADocumentUnderBothLocks(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	g, err := twolock.NewGeneration("g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	records := g.Records(now.Add(-time.Hour))
	pinned, err := NewPinnedLocks(nil, records)
	if err != nil || !pinned.Locked() || pinned.rotationKeys() != len(twolock.Required()) {
		t.Fatalf("got %v, want a locked set rotating a whole generation", err)
	}
	payload, _ := json.Marshal(docClaims{Freshness: freshAt(now, 1)})
	envelope, err := twolock.SignEnvelope(g, string(dsse.PayloadTypeC9DesiredState), payload)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyDocument(pinned, dsse.PayloadTypeC9DesiredState, string(envelope), now, nil)
	if err != nil || verified.KeyID == "" {
		t.Fatalf("got %+v, %v, want the document verified and its ECDSA lock named", verified, err)
	}
	lockedEdgesRefuse(t, pinned, records, string(envelope), now)
}

func lockedEdgesRefuse(t *testing.T, pinned Pinned, records []twolock.KeyRecord, envelope string, now time.Time) {
	t.Helper()
	if signer := lockset.Signer(nil, dsse.PayloadTypeC9DesiredState, envelope, now); signer != "" {
		t.Fatalf("got signer %q with no keys, want none", signer)
	}
	if signer := lockset.Signer(pinned.keys, dsse.PayloadTypeC9DesiredState, "{}", now); signer != "" {
		t.Fatalf("got signer %q for an envelope that does not verify, want none", signer)
	}
	if _, err := NewPinnedLocks(nil, nil); err == nil {
		t.Fatal("an empty record list was pinned")
	}
	bad := append([]twolock.KeyRecord(nil), records...)
	bad[0].KID = "k1:00000000000000000000000000000000"
	if _, err := NewPinnedLocks(nil, bad); err == nil {
		t.Fatal("a record whose kid is not its key's id was pinned")
	}
}
