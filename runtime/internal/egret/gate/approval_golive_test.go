package gate

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// goLiveWorld is a production world whose gate keeps Go live confirmations in an in-memory store.
func goLiveWorld(t *testing.T) (*world, *seams.FakeGoLiveConfirmations) {
	t.Helper()
	w := newWorld(t, Production, nil)
	confirmations := &seams.FakeGoLiveConfirmations{}
	opts := w.gate.opts
	opts.GoLive = confirmations
	gate, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	w.gate = gate
	return w, confirmations
}

// @obligation UE-25
// @obligation AC-35
// TestUE25TouchIDAloneWaitsForTheGoLiveConfirmation proves a production release with its Touch ID approval is
// refused with golive-no-passkey, a passing refusal, and waits in its environment; once a person confirms its digest
// it runs.
func TestUE25TouchIDAloneWaitsForTheGoLiveConfirmation(t *testing.T) {
	w, confirmations := goLiveWorld(t)
	one := w.release(rel{sequence: 1})
	s := statement{sequence: 5, releases: []string{digestOf(one)}}
	err := w.promote(one, s)
	wantPassing(t, "Touch ID alone", err, true)
	wantCode(t, "Touch ID alone", err, chain.CodeGoLiveNoPasskey)
	if environment, ok, _ := confirmations.Waiting(context.Background(), digestOf(one)); !ok ||
		environment != Production {
		t.Fatalf("got %q, %v, want the release waiting in production", environment, ok)
	}
	if len(w.ledger.load().Releases) != 0 || w.ledger.load().Pending == nil {
		t.Fatal("got the release run, or not kept as pending, before its confirmation")
	}
	confirm := seams.Confirmation{ReleaseDigest: digestOf(one), Environment: Production, Person: personA, At: w.now}
	if err := confirmations.Confirm(context.Background(), confirm); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "after the confirmation", w.promote(one, s), admitted)
}

// @obligation UE-25
// @obligation AC-35
// TestUE25AOneByteChangeIsNotConfirmed proves a confirmation binds the exact release digest: a release one byte
// different from the confirmed one, here one letter of the name, still waits.
func TestUE25AOneByteChangeIsNotConfirmed(t *testing.T) {
	w, confirmations := goLiveWorld(t)
	one := w.release(rel{sequence: 1})
	changed := bytes.Replace(one, []byte(`"refund-helper"`), []byte(`"refund-helpes"`), 1)
	if err := confirmations.Wait(context.Background(), Production, digestOf(one)); err != nil {
		t.Fatal(err)
	}
	_ = confirmations.Confirm(context.Background(), seams.Confirmation{
		ReleaseDigest: digestOf(one), Environment: Production, Person: personA, At: w.now,
	})
	err := w.promote(changed, statement{sequence: 5, releases: []string{digestOf(changed)}})
	wantCode(t, "a one-byte change", err, chain.CodeGoLiveNoPasskey)
}

// @obligation UE-25
// TestUE25AConfirmationForAnotherEnvironmentDoesNotCount proves a confirmation recorded for another environment does
// not let the release run here.
func TestUE25AConfirmationForAnotherEnvironmentDoesNotCount(t *testing.T) {
	w, confirmations := goLiveWorld(t)
	one := w.release(rel{sequence: 1})
	_ = confirmations.Wait(context.Background(), "production-eu", digestOf(one))
	_ = confirmations.Confirm(context.Background(), seams.Confirmation{
		ReleaseDigest: digestOf(one), Environment: "production-eu", Person: personA, At: w.now,
	})
	wantCode(t, "another environment", w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}}),
		chain.CodeGoLiveNoPasskey)
}

// @obligation UE-25
// TestUE25APausedKeyIsRefusedBeforeTheGoLiveCheck proves AC-36: a paused removed key that co-signs a production
// release with a Go live confirmation is refused with key-paused-removal first.
func TestUE25APausedKeyIsRefusedBeforeTheGoLiveCheck(t *testing.T) {
	w, confirmations := goLiveWorld(t)
	opts := w.gate.opts
	opts.Paused = &seams.FakePausedKeys{Keys: []seams.PausedKey{{
		KeyID: string(w.ring.b.entry.KeyID), Person: personB, Since: w.now, FinalAt: w.now.Add(72 * time.Hour),
	}}}
	gate, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	w.gate = gate
	one := w.release(rel{sequence: 1})
	_ = confirmations.Wait(context.Background(), Production, digestOf(one))
	_ = confirmations.Confirm(context.Background(), seams.Confirmation{
		ReleaseDigest: digestOf(one), Environment: Production, Person: personA, At: w.now,
	})
	wantCode(t, "a paused co-signer", w.promote(one, statement{sequence: 5, releases: []string{digestOf(one)}}),
		chain.CodeKeyPausedRemoval)
}

// brokenConfirmations fails every read or write.
type brokenConfirmations struct {
	seams.FakeGoLiveConfirmations
	confirmedErr, waitErr error
}

func (b *brokenConfirmations) Confirmed(context.Context, string) (seams.Confirmation, bool, error) {
	return seams.Confirmation{}, false, b.confirmedErr
}

func (b *brokenConfirmations) Wait(context.Context, string, string) error { return b.waitErr }

// TestGoLiveStoreFailuresAreErrorsWithNoCode proves a confirmation store that cannot be read or written stops the
// release with an error that carries no code, tried again later.
func TestGoLiveStoreFailuresAreErrorsWithNoCode(t *testing.T) {
	for name, broken := range map[string]*brokenConfirmations{
		"read": {confirmedErr: errors.New("disk")}, "write": {waitErr: errors.New("disk")},
	} {
		w := newWorld(t, Production, nil)
		w.gate.opts.GoLive = broken
		err := w.gate.GoLiveConfirmed(context.Background(), "sha256:aa")
		if err == nil || codeOf(err) != "" {
			t.Fatalf("%s: got %v, want an error with no code", name, err)
		}
	}
}
