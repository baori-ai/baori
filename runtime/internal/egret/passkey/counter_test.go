package passkey

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

// TestCountersAndRecordsOnABrokenFolder proves a counter file that cannot be read refuses the assertion and an
// unreadable record is skipped.
func TestCountersAndRecordsOnABrokenFolder(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	counter := filepath.Join(r.dir, folder, personA+".counter")
	if err := os.WriteFile(counter, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA))); err == nil || seamstest.IsCode(err, "") {
		t.Fatalf("got %v, want an error for an unreadable counter", err)
	}
	_ = os.Remove(counter)
	_ = os.Mkdir(counter, 0o700)
	if _, err := r.v.store.counter(personA); err == nil {
		t.Fatal("got a counter read from a folder")
	}
	if err := r.v.store.setCounter(personA, 3); err == nil {
		t.Fatal("got a counter written over a folder")
	}
	_ = os.WriteFile(filepath.Join(r.dir, folder, personB+".json"), []byte("{"), 0o600)
	if _, _, ok := r.v.store.find([]byte("x")); ok {
		t.Fatal("got a credential from a broken record")
	}
	if _, ok := publicKey("!"); ok {
		t.Fatal("got a key from text that is not base64")
	}
}

// TestPersonsThatCannotBeReadRefuse proves a policy that cannot be read refuses the assertion with no code.
func TestPersonsThatCannotBeReadRefuse(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
	_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA)))
	if err == nil || codeOf(err) != codeFailed {
		t.Fatalf("got %v, want an error with no code", err)
	}
}

// TestStoreRefusesRepeatsAndBrokenFolders proves a code is taken once, a record is written once and a folder that
// cannot be written refuses each write.
func TestStoreRefusesRepeatsAndBrokenFolders(t *testing.T) {
	r := newRig(t)
	if err := r.v.store.takeCode("NOPE"); !seamstest.IsCode(err, chain.CodePasskeyEnrolCode) {
		t.Fatalf("got %v, want a code that is not there refused", err)
	}
	key := newAuthenticator(t).key
	if err := r.v.store.add(personA, []byte("id"), &key.PublicKey, r.clock.now); err != nil {
		t.Fatal(err)
	}
	if err := r.v.store.add(personA, []byte("id"), &key.PublicKey, r.clock.now); !errors.Is(err, ErrRegistered) {
		t.Fatalf("got %v, want ErrRegistered", err)
	}
	broken := store{dir: filepath.Join(t.TempDir(), "missing")}
	if err := broken.add(personA, []byte("id"), &key.PublicKey, r.clock.now); err == nil {
		t.Fatal("got a record in a folder that is not there")
	}
	if err := broken.setCounter(personA, 1); err == nil {
		t.Fatal("got a counter in a folder that is not there")
	}
	codes := filepath.Join(r.dir, folder, codesFolder)
	_ = os.RemoveAll(codes)
	_ = os.WriteFile(codes, nil, 0o600)
	if _, err := IssueCode(r.dir, personA, r.clock.now); err == nil {
		t.Fatal("got a code kept where the codes folder is a file")
	}
}

// TestEnrolRefusesAnotherChallengeOrAPolicyItCannotRead proves an enrol answering a challenge of another purpose is
// passkey-refused and a policy that cannot be read refuses with no code.
func TestEnrolRefusesAnotherChallengeOrAPolicyItCannotRead(t *testing.T) {
	r := newRig(t)
	code, _ := IssueCode(r.dir, personA, r.clock.now)
	_, err := r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(seams.PurposeShow, "")))
	if !seamstest.IsCode(err, chain.CodePasskeyRefused) {
		t.Fatalf("got %v, want passkey-refused", err)
	}
	r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
	_, err = r.v.Enrol(context.Background(), code, newAuthenticator(t).register(r.challenge(PurposeEnrol, "")))
	if err == nil || codeOf(err) != codeFailed {
		t.Fatalf("got %v, want an error with no code", err)
	}
	attestation := newAuthenticator(t).register(r.challenge(PurposeEnrol, ""))
	attestation.AttestationObject = []byte{0xa0}
	r.v.opts.Persons = func(context.Context) ([]string, error) { return r.persons, nil }
	if _, err := r.v.Enrol(context.Background(), code, attestation); !seamstest.IsCode(err, chain.CodePasskeyRefused) {
		t.Fatalf("got %v, want a broken attestation refused", err)
	}
}

// @obligation UE-24
// TestUE24AnAuthenticatorThatDoesNotCountIsAccepted proves a stored and a received counter both 0 (a synced platform
// passkey, WebAuthn section 6.1.1) verify again and again, and once the counter rose a 0 or an equal one is refused.
func TestUE24AnAuthenticatorThatDoesNotCountIsAccepted(t *testing.T) {
	r := newRig(t)
	a := r.enrol(personA)
	a.still = true
	for range 2 {
		if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
			a.assert(r.challenge(seams.PurposeGoLive, digestA))); err != nil {
			t.Fatalf("a passkey that does not count was refused: %v", err)
		}
	}
	a.counter = 5
	if _, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
		a.assert(r.challenge(seams.PurposeGoLive, digestA))); err != nil {
		t.Fatalf("a rising counter was refused: %v", err)
	}
	for _, again := range []uint32{0, 5} {
		a.counter = again
		_, err := r.v.Verify(context.Background(), seams.PurposeGoLive, digestA,
			a.assert(r.challenge(seams.PurposeGoLive, digestA)))
		if !seamstest.IsCode(err, chain.CodePasskeyRefused) {
			t.Fatalf("a counter of %d after 5 got %v, want passkey-refused", again, err)
		}
	}
}
