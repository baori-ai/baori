package testenv

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/policyfeed"
)

// @obligation UE-31
func TestAMessageWithNoRecipientIsHeldAndAFailingStoreOrCountsFileIsReported(t *testing.T) {
	r := newRig(t)
	r.checked(mailConn)
	if decision := r.deliver(mailConn); decision.Reason != ReasonOutsideReach {
		t.Fatalf("a message with no recipient was %+v", decision)
	}
	if err := os.RemoveAll(r.dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.dir, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.guard.Deliver(mailConn, []string{stranger}, nil); err == nil {
		t.Fatal("a message that could not be kept gave no error")
	}
	if _, err := r.guard.Deliver("other", []string{qa}, json.RawMessage(`{`)); err == nil {
		t.Fatal("a message that does not encode gave no error")
	}
}

// @obligation UE-31
func TestACountsFileThatCannotBeWrittenIsLoggedAndNeverRefusesAMessage(t *testing.T) {
	r := newRig(t)
	store := r.guard.options.Store
	var logs bytes.Buffer
	guard, err := New(Options{
		Environment: staging, Clock: r.guard.options.Clock, Store: store, Logger: slog.New(slog.NewTextHandler(&logs, nil)),
		View:   func() (View, bool) { return r.view, true },
		Counts: func(policyfeed.EnvCounts) error { return errors.New("disk full") },
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision, err := guard.Deliver(mailConn, []string{qa}, nil); err != nil || decision.Outcome != OutcomeHeld {
		t.Fatalf("a message with no counts file was %+v, %v", decision, err)
	}
	if !strings.Contains(logs.String(), "counts file was not written") {
		t.Fatalf("the failure was not logged: %s", logs.String())
	}
	quiet, err := New(Options{
		Environment: staging, Clock: r.guard.options.Clock, Store: store,
		View: func() (View, bool) { return r.view, true },
	})
	if err != nil || quiet.options.Logger == nil {
		t.Fatalf("a guard with no logger or counts sink gave %v", err)
	}
	quiet.publish()
	if quiet.options.Member != nil {
		t.Fatal("a member predicate appeared from nowhere")
	}
	if decision, _ := quiet.Deliver(mailConn, []string{boss}, nil); decision.Reason != ReasonOutsideReach {
		t.Fatalf("a member with no member predicate was %+v", decision)
	}
}

// @obligation UE-31
func TestAHeldFileThatVanishedOrCannotBeReadIsRefused(t *testing.T) {
	r := newRig(t)
	store := r.guard.options.Store
	held := r.deliver(mailConn, stranger)
	path := filepath.Join(r.dir, "2026-11-26", held.HeldID+".held")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(held.HeldID); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("a folder where the file was gave %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	valid := Held{Connection: "x"}
	id, err := store.Put(valid)
	if err != nil {
		t.Fatal(err)
	}
	sealed := store.aead.Seal( //nolint:gosec // a fixed nonce for a message broken on purpose
		make([]byte, store.aead.NonceSize()), make([]byte, store.aead.NonceSize()), []byte("{"), []byte(id))
	if err := os.WriteFile(filepath.Join(r.dir, "2026-11-26", id+".held"), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(id); !errors.Is(err, ErrSealed) {
		t.Fatalf("a message that opens to nonsense gave %v", err)
	}
}

// @obligation UE-31
// TestUE31TheReferenceAStepIsToldNeverReleasesTheHeldMessage proves the name a step is given for its held message is
// stable, differs from the id, differs per message and finds no held message when asked for one.
func TestUE31TheReferenceAStepIsToldNeverReleasesTheHeldMessage(t *testing.T) {
	r := newRig(t)
	first, second := r.deliver(mailConn, stranger), r.deliver(mailConn, stranger)
	store := r.guard.options.Store
	reference := store.Reference(first.HeldID)
	stable := reference == store.Reference(first.HeldID)
	if reference == first.HeldID || strings.Contains(reference, first.HeldID) || !stable ||
		reference == store.Reference(second.HeldID) {
		t.Fatalf("the reference %q is not an opaque, stable name of %q", reference, first.HeldID)
	}
	if _, err := store.Get(reference); !errors.Is(err, ErrNoHeld) {
		t.Fatalf("the reference opened a held message: %v", err)
	}
}
