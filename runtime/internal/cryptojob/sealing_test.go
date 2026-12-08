package cryptojob

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

func TestAC7SealAndOpenTheTaggedFormat(t *testing.T) {
	k := secret(t, "s1:memory-1", aes)
	r := ring{current: k}
	sealed, err := Seal(r, now, []byte("a memory value"), []byte("tenant/memory/field"))
	if err != nil {
		t.Fatal(err)
	}
	head := append([]byte{0xB5, 0x53, 0x01, 0x01, byte(len("s1:memory-1"))}, "s1:memory-1"...)
	if !bytes.HasPrefix(sealed, head) || len(sealed) != len(head)+12+len("a memory value")+16 {
		t.Fatalf("the sealed value is not FR-47: %x", sealed[:len(head)])
	}
	plaintext, opened, err := Open(r, now, sealed, []byte("tenant/memory/field"))
	if err != nil || string(plaintext) != "a memory value" {
		t.Fatalf("round trip: %v", err)
	}
	if opened != (Opened{CipherID: 1, KeyID: "s1:memory-1"}) {
		t.Fatalf("opened: %+v", opened)
	}
	refusesMovedValues(t, r, k, sealed)
}

func refusesMovedValues(t *testing.T, r ring, k SecretKey, sealed []byte) {
	t.Helper()
	if _, _, err := Open(r, now, sealed, []byte("other/memory/field")); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a value moved to another field opened: %v", err)
	}
	moved := append([]byte(nil), sealed...)
	moved[len(moved)-1] ^= 1
	if _, _, err := Open(r, now, moved, []byte("tenant/memory/field")); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a tampered value opened: %v", err)
	}
	newer := ring{current: secret(t, "s1:memory-2", aes), keys: []SecretKey{k}}
	if _, opened, err := Open(newer, now, sealed, []byte("tenant/memory/field")); err != nil || !opened.Stale {
		t.Fatalf("a value under an older key is not stale: %+v %v", opened, err)
	}
	if _, _, err := Open(ring{}, now, sealed, []byte("tenant/memory/field")); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("a value under an unknown key: %v", err)
	}
}

func TestAC7SealRefusesWrongKeys(t *testing.T) {
	ctx := []byte("c")
	cases := map[string]KeyRing{
		"no ring":         nil,
		"no current key":  ring{},
		"a mac key":       ring{current: secret(t, "s1:mac", "hmac-sha256")},
		"a raw key":       ring{current: RawSecret(make([]byte, 32))},
		"a short aes key": ring{current: &secretKey{id: "s1:short", alg: aes, material: make([]byte, 16)}},
		"a bad id":        ring{current: &secretKey{id: "has space", alg: aes, material: make([]byte, 32)}},
		"a foreign key":   ring{current: foreign{}},
	}
	for name, r := range cases {
		if _, err := Seal(r, now, []byte("p"), ctx); err == nil {
			t.Fatalf("Seal took %s", name)
		}
	}
}

type foreign struct{}

func (foreign) ID() KeyID { return "s1:foreign" }

func (foreign) Algorithm() string { return aes }

func TestAC7UnknownCipherIsRefusedNotGuessed(t *testing.T) {
	k := secret(t, "s1:k", aes)
	r := ring{current: k, legacy: []SecretKey{k}}
	sealed, err := Seal(r, now, []byte("p"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []byte{0x00, 0xFE, 0x7F} {
		bad := append([]byte(nil), sealed...)
		bad[3] = id
		if _, _, err := Open(r, now, bad, nil); !errors.Is(err, ErrUnknownCipher) {
			t.Fatalf("cipher id %d: %v", id, err)
		}
	}
}

func TestAC7LegacyValuesOpenUntilTheEndDate(t *testing.T) {
	old, k := secret(t, "s1:old", aes), secret(t, "s1:new", aes)
	legacy := legacySeal(t, old.(*secretKey).material, []byte("an old value"), []byte("ctx"))
	r := ring{current: k, legacy: []SecretKey{k, old}}
	plaintext, opened, err := Open(r, now, legacy, []byte("ctx"))
	want := Opened{Legacy: true, KeyID: "s1:old", Stale: true}
	if err != nil || string(plaintext) != "an old value" || opened != want {
		t.Fatalf("legacy open: %+v %v", opened, err)
	}
	if _, _, err := Open(r, now, legacy, []byte("other")); !errors.Is(err, ErrUnknownCipher) {
		t.Fatalf("a legacy value under another context: %v", err)
	}
	after := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	if _, _, err := Open(r, after, legacy, []byte("ctx")); !errors.Is(err, ErrUnknownCipher) {
		t.Fatalf("a legacy value opened after the end date: %v", err)
	}
}

// legacySeal writes the older untagged form, nonce || ciphertext with the context alone as additional data.
func legacySeal(t *testing.T, key, plaintext, context []byte) []byte {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	d, err := named[interface {
		NonceSize() int
		Seal(key, nonce, plaintext, ad []byte) ([]byte, error)
		Name() string
	}](suite.JobSeal, "", untagged)
	if err != nil || s == nil {
		t.Fatal(err)
	}
	nonce := bytes.Repeat([]byte{9}, d.NonceSize())
	body, err := d.Seal(key, nonce, plaintext, context)
	if err != nil {
		t.Fatal(err)
	}
	return append(nonce, body...)
}

func TestAC7MalformedSealedValues(t *testing.T) {
	k := secret(t, "s1:k", aes)
	r := ring{current: k}
	head := []byte{0xB5, 0x53, 0x01, 0x01}
	noKeyID := append(append([]byte(nil), head...), 0)
	cases := map[string][]byte{
		"nothing":               nil,
		"no key id":             noKeyID,
		"a key id too long":     append(append([]byte(nil), head...), 40, 'a'),
		"a key id with a space": append(append([]byte(nil), head...), 3, 'a', ' ', 'b'),
		"too short for a nonce": append(append([]byte(nil), head...), 4, 's', '1', ':', 'k', 1),
		"a key the ring lacks":  append(append([]byte(nil), head...), 1, 'x', 1, 2, 3, 4, 5, 6),
	}
	for name, sealed := range cases {
		if _, _, err := Open(r, now, sealed, nil); err == nil {
			t.Fatalf("%s opened", name)
		}
	}
	if _, _, err := Open(nil, now, noKeyID, nil); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("a nil ring: %v", err)
	}
	wrongAlg := ring{current: k, keys: []SecretKey{secret(t, "s1:mac", "hmac-sha256")}}
	sealed, err := Seal(ring{current: &secretKey{id: "s1:mac", alg: aes, material: make([]byte, 32)}}, now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(wrongAlg, now, sealed, nil); !errors.Is(err, ErrWrongKey) {
		t.Fatalf("a mac key opened a sealed value: %v", err)
	}
}
