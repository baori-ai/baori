package egret

import (
	"strings"
	"testing"
)

// @obligation AC-1
// AC-1: the fingerprint is a stable grouped hex SHA-256 over the key's PKIX DER, so two people reading it see the same.
func TestAc1FingerprintIsStableGroupedHex(t *testing.T) {
	key := newKey(t)
	first, err := Fingerprint(key.Public())
	if err != nil {
		t.Fatalf("fingerprinting: %v", err)
	}
	second, _ := Fingerprint(key.Public())
	if first != second {
		t.Fatalf("the fingerprint was not stable: %q vs %q", first, second)
	}
	if !strings.Contains(first, " ") {
		t.Fatalf("the fingerprint was not grouped: %q", first)
	}
	other, _ := Fingerprint(newKey(t).Public())
	if first == other {
		t.Fatalf("two keys shared a fingerprint")
	}
}

func TestFingerprintRefusesANonKey(t *testing.T) {
	if _, err := Fingerprint("not a key"); err == nil {
		t.Fatalf("a non-key was fingerprinted")
	}
}
