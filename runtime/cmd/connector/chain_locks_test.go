package main

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The connector's audit log signs a record that stores a request with both locks of its key store's generation, so
// a saved request is written, never refused for want of a lock signer and never with one lock.
func TestTheConnectorAuditLogSignsAStoredRequestWithTheKeyStoresLocks(t *testing.T) {
	crypto, err := startCrypto(t.Context(), envFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	parts, err := (wiring{ctx: t.Context(), clock: chainClock{}, crypto: crypto}).chainOf(envFrom(nil), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if parts.audit.Locks == nil {
		t.Fatal("the audit log has no lock signer")
	}
	record := chain.AuditRecord{At: time.Now(), Event: chain.EventEraseRequest, Stored: "{}"}
	if err := parts.audit.Record(record); err != nil {
		t.Fatalf("a stored request was refused: %v", err)
	}
	if plain := openParts(t); plain.audit.Locks != nil {
		t.Fatal("a connector with no cryptography got a lock signer")
	}
}
