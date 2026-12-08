package memory

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

func TestMemoryDerivesASealKeyAndADigestKeyThatDifferFromEachOtherAndTheRoot(t *testing.T) {
	root := bytes.Repeat([]byte{7}, 32)
	keys := mustDerive(t, root)
	if len(keys.Seal) != 32 || len(keys.Digest) != 32 {
		t.Fatalf("got %d and %d bytes", len(keys.Seal), len(keys.Digest))
	}
	if bytes.Equal(keys.Seal, keys.Digest) || bytes.Equal(keys.Seal, root) || bytes.Equal(keys.Digest, root) {
		t.Fatal("the derived keys repeat each other or the root")
	}
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte("baori memory seal key v1"))
	if !bytes.Equal(keys.Seal, mac.Sum(nil)) {
		t.Fatal("the seal key is not the HMAC-SHA256 of its label")
	}
	again := mustDerive(t, root)
	if !bytes.Equal(again.Seal, keys.Seal) || !bytes.Equal(again.Digest, keys.Digest) {
		t.Fatal("the same root gave other keys")
	}
	if mustDigest(t, keys.Digest, "c-42") == mustDigest(t, root, "c-42") {
		t.Fatal("a digest under the derived key equals one under the root")
	}
}

func TestAc10TheSignInKeyHasItsOwnLabelAndNeverEqualsAnotherKey(t *testing.T) {
	root := bytes.Repeat([]byte{9}, 32)
	keys := mustDerive(t, root)
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte("baori connection sign-in seal key v1"))
	if !bytes.Equal(keys.SignIn, mac.Sum(nil)) {
		t.Fatal("the sign-in key is not the HMAC-SHA256 of its own label")
	}
	for _, other := range [][]byte{keys.Seal, keys.Digest, keys.Input, root} {
		if bytes.Equal(keys.SignIn, other) {
			t.Fatal("the sign-in key repeats another key")
		}
	}
}

func TestAC117TheTicketKeyHasItsOwnLabelAndNeverEqualsAnotherKey(t *testing.T) {
	root := bytes.Repeat([]byte{9}, 32)
	keys := mustDerive(t, root)
	mac := hmac.New(sha256.New, root)
	mac.Write([]byte("baori slow tool ticket key v1"))
	if !bytes.Equal(keys.Ticket, mac.Sum(nil)) {
		t.Fatal("the ticket key is not the HMAC-SHA256 of its own label")
	}
	for _, other := range [][]byte{keys.Seal, keys.Digest, keys.Input, keys.SignIn, root} {
		if bytes.Equal(keys.Ticket, other) {
			t.Fatal("the ticket key repeats another key")
		}
	}
}

// @obligation AC-6
// TestAnEmptyMemoryKeyGivesAnErrorAndNothingDerived proves the derivation and digest refuse an empty key with a
// sentence that names no key material, and give no key or digest to use.
func TestAnEmptyMemoryKeyGivesAnErrorAndNothingDerived(t *testing.T) {
	keys, err := Derive(nil)
	if !errors.Is(err, ErrEmptyKey) || keys.Seal != nil || keys.Digest != nil {
		t.Fatalf("an empty memory key gave %v, %v", keys, err)
	}
	if digest, err := Digest(nil, "customer", "c-42"); !errors.Is(err, ErrEmptyKey) || digest != "" {
		t.Fatalf("an empty digest key gave %q, %v", digest, err)
	}
	root := bytes.Repeat([]byte{7}, 32)
	if got, err := Derive(root); err != nil || len(got.Seal) != 32 {
		t.Fatalf("a good key gave %v", err)
	}
	if digest, err := Digest(root, "customer", "c-42"); err != nil || len(digest) != 76 {
		t.Fatalf("a good digest key gave %q, %v", digest, err)
	}
}

// @obligation AC-6
// TestASuiteThatIsNotStartedGivesItsOwnRefusalNotTheEmptyKeySentence proves a mac job that cannot run, as one whose
// suite is not started, refuses the derivation and the digest with the job's own error, never ErrEmptyKey and never a
// panic, and gives nothing to use.
func TestASuiteThatIsNotStartedGivesItsOwnRefusalNotTheEmptyKeySentence(t *testing.T) {
	notStarted := func(cryptojob.SecretKey, []byte) ([]byte, error) { return nil, cryptojob.ErrNotBuilt }
	root := bytes.Repeat([]byte{7}, 32)
	keys, err := deriveWith(notStarted, root)
	if !errors.Is(err, cryptojob.ErrNotBuilt) || errors.Is(err, ErrEmptyKey) || keys.Seal != nil {
		t.Fatalf("a suite not started gave %v, %v", keys, err)
	}
	digest, err := digestWith(notStarted, root, "customer", "c-42")
	if !errors.Is(err, cryptojob.ErrNotBuilt) || errors.Is(err, ErrEmptyKey) || digest != "" {
		t.Fatalf("a suite not started gave %q, %v", digest, err)
	}
}

func mustDerive(t *testing.T, root []byte) Keys {
	t.Helper()
	keys, err := Derive(root)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func mustDigest(t *testing.T, key []byte, id string) string {
	t.Helper()
	digest, err := Digest(key, "customer", id)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
