package chain

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// @obligation AC-26

type auditKit struct {
	gen  twolock.Generation
	keys *dsse.KeySet
	log  *AuditLog
	out  *bytes.Buffer
	at   time.Time
}

func newAuditKit(t *testing.T) auditKit {
	t.Helper()
	gen, err := twolock.NewGeneration("g1", nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := dsse.NewLockSigner(gen)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	keys, err := dsse.LockKeySet(gen.Records(at.Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	return auditKit{gen: gen, keys: keys, log: &AuditLog{W: out, Locks: signer}, out: out, at: at}
}

func storing(at time.Time) AuditRecord {
	return AuditRecord{
		At: at, Event: EventApprovalAccepted, KeyID: "person-key-1", Digest: "sha256:" + strings.Repeat("a", 64),
		Stored: `{"request":"signed-by-the-server"}`,
	}
}

// TestAC26AnAuditRecordThatStoresARequestCarriesBothLocks proves the line of a record that stores a request is a DSSE
// envelope with one signature per lock of the suite, and that it reads back under the key records by the two-lock rule.
func TestAC26AnAuditRecordThatStoresARequestCarriesBothLocks(t *testing.T) {
	kit := newAuditKit(t)
	if err := kit.log.Record(storing(kit.at)); err != nil {
		t.Fatalf("got %v, want the record written", err)
	}
	line := bytes.TrimSpace(kit.out.Bytes())
	var envelope dsse.Envelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Signatures) != len(twolock.Required()) || len(envelope.Signatures) < 2 {
		t.Fatalf("got %d signatures, want one per lock", len(envelope.Signatures))
	}
	record, generation, err := ReadStored(line, kit.keys, kit.at)
	if err != nil || generation != "g1" {
		t.Fatalf("got %v %q, want the record read from generation g1", err, generation)
	}
	if record != storing(kit.at) {
		t.Fatalf("got %+v, want the record as written, naming the person's key id", record)
	}
}

// TestAC26ARecordThatStoresARequestIsNeverWrittenWithOneLock proves no lock signer refuses the record and writes
// nothing, a plain record stays a plain line, and a line cut to one lock or changed after it was written is refused.
func TestAC26ARecordThatStoresARequestIsNeverWrittenWithOneLock(t *testing.T) {
	kit := newAuditKit(t)
	unlocked := &AuditLog{W: kit.out}
	if err := unlocked.Record(storing(kit.at)); !errors.Is(err, ErrAuditUnlocked) || kit.out.Len() != 0 {
		t.Fatalf("got %v and %d bytes written, want ErrAuditUnlocked and nothing written", err, kit.out.Len())
	}
	if err := kit.log.Record(AuditRecord{At: kit.at, Event: EventBreakGlass}); err != nil ||
		strings.Contains(kit.out.String(), "signatures") {
		t.Fatalf("got %v %q, want a plain line for a record that stores nothing", err, kit.out.String())
	}
	kit.out.Reset()
	if err := kit.log.Record(storing(kit.at)); err != nil {
		t.Fatal(err)
	}
	var envelope dsse.Envelope
	if err := json.Unmarshal(bytes.TrimSpace(kit.out.Bytes()), &envelope); err != nil {
		t.Fatal(err)
	}
	oneLock := envelope
	oneLock.Signatures = envelope.Signatures[:1]
	cut, _ := json.Marshal(oneLock)
	if _, _, err := ReadStored(cut, kit.keys, kit.at); err == nil {
		t.Fatalf("got a record with one lock read, want it refused")
	}
	changed := bytes.Replace(bytes.TrimSpace(kit.out.Bytes()), []byte(`"payload":"`), []byte(`"payload":"AA`), 1)
	if _, _, err := ReadStored(changed, kit.keys, kit.at); err == nil {
		t.Fatalf("got a changed record read, want it refused")
	}
}

// TestAC26ARecordIsRefusedUnderAnotherGeneration proves a stored record is read by generation: key records of another
// generation do not read it.
func TestAC26ARecordIsRefusedUnderAnotherGeneration(t *testing.T) {
	kit := newAuditKit(t)
	if err := kit.log.Record(storing(kit.at)); err != nil {
		t.Fatal(err)
	}
	other, err := twolock.NewGeneration("g2", nil)
	if err != nil {
		t.Fatal(err)
	}
	strangers, err := dsse.LockKeySet(other.Records(kit.at.Add(-time.Hour)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadStored(bytes.TrimSpace(kit.out.Bytes()), strangers, kit.at); err == nil {
		t.Fatalf("got a record read under another generation, want it refused")
	}
}
