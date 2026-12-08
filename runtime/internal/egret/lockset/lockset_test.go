package lockset

import (
	"encoding/base64"
	"encoding/pem"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

func generation(t *testing.T, now time.Time) (twolock.Generation, []twolock.KeyRecord) {
	t.Helper()
	g, err := twolock.NewGeneration("g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	return g, g.Records(now.Add(-time.Hour))
}

// @obligation AC-66
// TestAC66KeysOfAGenerationVerifyAndNameTheirECDSALock proves the keys of a generation are lock keys, a document
// the whole generation signed names its ECDSA lock, and an envelope no generation signed names none.
func TestAC66KeysOfAGenerationVerifyAndNameTheirECDSALock(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	g, records := generation(t, now)
	keys, err := Keys(records)
	if err != nil || len(keys) != len(records) || !Locked(keys) {
		t.Fatalf("got %d keys, %v, want one lock key per record", len(keys), err)
	}
	envelope, err := twolock.SignEnvelope(g, string(dsse.PayloadTypeC9DesiredState), []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	signer := Signer(keys, dsse.PayloadTypeC9DesiredState, string(envelope), now)
	if signer == "" {
		t.Fatalf("got signer %q, want the ECDSA lock", signer)
	}
	for _, key := range keys {
		if key.ID == signer && key.Public.(cryptojob.PublicKey).Algorithm != cryptojob.AlgECDSAP256 {
			t.Fatalf("signer %q is not the ECDSA lock", signer)
		}
	}
}

// @obligation AC-66
// TestAC66AnEnvelopeNoGenerationSignedNamesNone proves a key set naming a key twice, no keys, or an envelope that does
// not verify names no signer.
func TestAC66AnEnvelopeNoGenerationSignedNamesNone(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	g, records := generation(t, now)
	keys, err := Keys(records)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := twolock.SignEnvelope(g, string(dsse.PayloadTypeC9DesiredState), []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Signer(append(keys, keys...), dsse.PayloadTypeC9DesiredState, string(envelope), now); got != "" {
		t.Fatalf("got signer %q with a key named twice, want none", got)
	}
	if got := Signer(nil, dsse.PayloadTypeC9DesiredState, string(envelope), now); got != "" {
		t.Fatalf("got signer %q with no keys, want none", got)
	}
	if got := Signer(keys, dsse.PayloadTypeC9DesiredState, "{}", now); got != "" {
		t.Fatalf("got signer %q for an envelope that does not verify, want none", got)
	}
}

// @obligation AC-66
// TestAC66KeysRefuseAnEmptyOrUnreadableRecordList proves an empty list, or a record whose kid is not its key's id,
// is refused, and plain keys are not locked.
func TestAC66KeysRefuseAnEmptyOrUnreadableRecordList(t *testing.T) {
	_, records := generation(t, time.Unix(1_800_000_000, 0))
	if _, err := Keys(nil); err == nil {
		t.Fatal("an empty record list gave keys")
	}
	bad := append([]twolock.KeyRecord(nil), records...)
	bad[0].KID = "k1:00000000000000000000000000000000"
	if _, err := Keys(bad); err == nil {
		t.Fatal("a record whose kid is not its key's id gave keys")
	}
	if Locked(nil) || Locked([]dsse.Key{{ID: "plain", Public: "not a lock"}}) {
		t.Fatal("plain keys read as locked")
	}
}

// entriesOf is the rotation entries naming records, and the key id of the ECDSA lock among them.
func entriesOf(t *testing.T, records []twolock.KeyRecord) ([]Entry, string) {
	t.Helper()
	entries := make([]Entry, 0, len(records))
	ecdsa := ""
	for _, record := range records {
		pub := record.Pub
		if record.Alg == cryptojob.AlgECDSAP256 {
			ecdsa = record.KID
			der, err := base64.RawURLEncoding.DecodeString(record.Pub)
			if err != nil {
				t.Fatal(err)
			}
			pub = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
		}
		entries = append(entries, Entry{KeyID: record.KID, Scheme: record.Alg, PublicKey: pub})
	}
	return entries, ecdsa
}

// @obligation AC-66
// TestAC66RecordsReadARotationsEntriesAsOneGeneration proves a rotation's entries read back as the records they came
// from, named by the ECDSA lock, and a P-256 entry that is not a PEM public key is refused.
func TestAC66RecordsReadARotationsEntriesAsOneGeneration(t *testing.T) {
	_, records := generation(t, time.Unix(1_800_000_000, 0))
	entries, ecdsa := entriesOf(t, records)
	from := time.Unix(1_800_000_000, 0)
	got, err := Records(entries, from)
	if err != nil || len(got) != len(records) {
		t.Fatalf("got %d records, %v", len(got), err)
	}
	for i, record := range got {
		if record.Pub != records[i].Pub || record.Generation != ecdsa || record.ValidFrom != from.UTC().Format(time.RFC3339) {
			t.Fatalf("got %+v, want %+v named by %q", record, records[i], ecdsa)
		}
	}
	if _, err := Keys(got); err != nil {
		t.Fatalf("the records a rotation names do not pin: %v", err)
	}
}

// @obligation AC-66
// TestAC66AP256EntryThatIsNotAPEMKeyIsRefused proves a rotation's P-256 entry must be a PEM public key.
func TestAC66AP256EntryThatIsNotAPEMKeyIsRefused(t *testing.T) {
	from := time.Unix(1_800_000_000, 0)
	if _, err := Records([]Entry{{KeyID: "k", Scheme: cryptojob.AlgECDSAP256, PublicKey: "x"}}, from); err == nil {
		t.Fatal("a P-256 entry that is not a PEM public key was read")
	}
}
