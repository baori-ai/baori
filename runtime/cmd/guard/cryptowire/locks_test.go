package cryptowire

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// recordsOf gives the key records of the server-signing keys in a store, what a verifier pins.
func recordsOf(t *testing.T, w *Wired) []twolock.KeyRecord {
	t.Helper()
	entries, err := w.Store.List(t.Context(), keystore.PurposeServerSigning)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]twolock.KeyRecord, 0, len(entries))
	for _, e := range entries {
		out = append(out, twolock.RecordOf(cryptojob.PublicKey{
			ID: e.ID, Algorithm: e.Algorithm, Bytes: e.Public, Generation: e.Generation, ValidFrom: e.ValidFrom,
		}))
	}
	return out
}

// An audit record that stores a request is signed with both locks of the server's first generation, made at start,
// and reads back under its key records; a second call makes no second generation.
func TestTheLockSignerSignsAStoredAuditRecordWithBothLocksOfTheFirstGeneration(t *testing.T) {
	w := started(t, Config{})
	signer, err := w.LockSigner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.LockSigner(t.Context()); err != nil {
		t.Fatal(err)
	}
	records := recordsOf(t, w)
	if len(records) != len(twolock.Required()) || signer.KeyID() == "" {
		t.Fatalf("the store holds %d server-signing keys, want one generation of %d", len(records),
			len(twolock.Required()))
	}
	var line lineWriter
	audit := &chain.AuditLog{W: &line, Locks: signer}
	if err := audit.Record(chain.AuditRecord{At: time.Now(), Event: chain.EventEraseRequest, Stored: "{}"}); err != nil {
		t.Fatal(err)
	}
	keys, err := dsse.LockKeySet(records)
	if err != nil {
		t.Fatal(err)
	}
	if record, generation, err := chain.ReadStored(line, keys, time.Now()); err != nil || generation == "" ||
		record.Stored != "{}" {
		t.Fatalf("the stored record read back as %+v %q %v", record, generation, err)
	}
}

func TestTheLockSignerRefusesWhenTheStoreCannotGiveTheGeneration(t *testing.T) {
	w := started(t, Config{})
	w.Store = failingStore{Store: w.Store}
	if _, err := w.LockSigner(t.Context()); !errors.Is(err, ErrRefused) {
		t.Fatalf("a broken store gave %v", err)
	}
	broken := &locks{w: w}
	if broken.KeyID() != "" {
		t.Fatal("a broken store named a key id")
	}
	if _, err := broken.Sign(chain.PayloadTypeAuditRecord, []byte("{}")); err == nil {
		t.Fatal("a broken store signed")
	}
}

type lineWriter []byte

func (l *lineWriter) Write(p []byte) (int, error) {
	*l = append(*l, p...)
	return len(p), nil
}

var errDown = errors.New("the key store is down")

type failingStore struct{ keystore.Store }

func (failingStore) List(context.Context, keystore.Purpose) ([]keystore.Entry, error) {
	return nil, errDown
}

func (failingStore) Current(context.Context, keystore.Purpose, time.Time) ([]keystore.Key, error) {
	return nil, errDown
}
