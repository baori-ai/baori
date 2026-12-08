package memory

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"testing"
)

func TestMemoryDerivesASealKeyAndADigestKeyThatDifferFromEachOtherAndTheRoot(t *testing.T) {
	root := bytes.Repeat([]byte{7}, 32)
	keys := Derive(root)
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
	again := Derive(root)
	if !bytes.Equal(again.Seal, keys.Seal) || !bytes.Equal(again.Digest, keys.Digest) {
		t.Fatal("the same root gave other keys")
	}
	if Digest(keys.Digest, "customer", "c-42") == Digest(root, "customer", "c-42") {
		t.Fatal("a digest under the derived key equals one under the root")
	}
}

func TestAc10TheSignInKeyHasItsOwnLabelAndNeverEqualsAnotherKey(t *testing.T) {
	root := bytes.Repeat([]byte{9}, 32)
	keys := Derive(root)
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
	keys := Derive(root)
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
// TestAnEmptyMemoryKeyGivesAnErrorAndNothingDerived proves the checked derivation and digest refuse an empty key with
// a sentence that names no key material, and give no key or digest to use.
func TestAnEmptyMemoryKeyGivesAnErrorAndNothingDerived(t *testing.T) {
	keys, err := DeriveChecked(nil)
	if !errors.Is(err, ErrEmptyKey) || keys.Seal != nil || keys.Digest != nil {
		t.Fatalf("an empty memory key gave %v, %v", keys, err)
	}
	if digest, err := DigestChecked(nil, "customer", "c-42"); !errors.Is(err, ErrEmptyKey) || digest != "" {
		t.Fatalf("an empty digest key gave %q, %v", digest, err)
	}
	root := bytes.Repeat([]byte{7}, 32)
	if got, err := DeriveChecked(root); err != nil || !bytes.Equal(got.Seal, Derive(root).Seal) {
		t.Fatalf("a good key gave %v", err)
	}
	if digest, err := DigestChecked(root, "customer", "c-42"); err != nil || digest != Digest(root, "customer", "c-42") {
		t.Fatalf("a good digest key gave %q, %v", digest, err)
	}
}
