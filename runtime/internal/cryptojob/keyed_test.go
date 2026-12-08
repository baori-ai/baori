package cryptojob

import (
	"encoding/hex"
	"errors"
	"testing"
)

func TestAC7StampsAndKeySplitting(t *testing.T) {
	jefe := RawSecret([]byte("Jefe"))
	want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	for _, stamp := range []func(SecretKey, []byte) ([]byte, error){MAC, KeyedDigest} {
		out, err := stamp(jefe, []byte("what do ya want for nothing?"))
		if err != nil || hex.EncodeToString(out) != want {
			t.Fatalf("stamp: %x %v", out, err)
		}
		if _, err := stamp(secret(t, "s1:seal", aes), nil); !errors.Is(err, ErrWrongKey) {
			t.Fatalf("a sealing key stamped: %v", err)
		}
		if _, err := stamp(nil, nil); !errors.Is(err, ErrWrongKey) {
			t.Fatalf("a nil key stamped: %v", err)
		}
	}
}

func TestAC7KeySplittingAndDigest(t *testing.T) {
	jefe := RawSecret([]byte("Jefe"))
	derived, err := DeriveKey(secret(t, "s1:held", "hkdf-sha256"), []byte("salt"), "held", 32)
	if err != nil || len(derived) != 32 {
		t.Fatalf("DeriveKey: %v", err)
	}
	if _, err := DeriveKey(jefe, nil, "x", 0); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("DeriveKey took length 0: %v", err)
	}
	sum, err := Digest([]byte("abc"))
	if err != nil || hex.EncodeToString(sum) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("Digest: %x %v", sum, err)
	}
}
