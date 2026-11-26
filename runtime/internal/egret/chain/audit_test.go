package chain

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// TestAuditLogWritesOneLinePerRecord proves each audit record is one JSON line in UTC with the empty fields left out,
// and that a record that cannot be encoded or written is an error.
func TestAuditLogWritesOneLinePerRecord(t *testing.T) {
	var out bytes.Buffer
	log := &AuditLog{W: &out}
	at := time.Date(2026, 11, 25, 15, 0, 0, 0, time.FixedZone("CET", 3600))
	if err := log.Record(AuditRecord{At: at, Event: EventPolicyRefused, Code: codeKeyRemoved}); err != nil {
		t.Fatalf("got %v, want the record written", err)
	}
	want := `{"at":"2026-11-25T14:00:00Z","event":"policy-refused","code":"policy-key-removed"}` + "\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	if err := log.Record(AuditRecord{At: time.Date(10_000, 1, 1, 0, 0, 0, 0, time.UTC)}); err == nil {
		t.Fatalf("got a time JSON cannot hold written, want an error")
	}
	broken := &AuditLog{W: brokenWriter{}}
	if err := broken.Record(AuditRecord{At: at, Event: EventBreakGlass}); err == nil {
		t.Fatalf("got a failed write reported as written, want an error")
	}
}
