package keystore

import (
	"bytes"
	"context"
	"testing"

	keymaterial "github.com/baori-ai/baori/runtime/internal/cryptojob/internal/material"
)

// The export reader and the derivation give copies: changing what they gave never changes the stored key.
func TestExportMaterialAndDerivedFromGiveCopiesOfTheStoredBytes(t *testing.T) {
	material := bytes.Repeat([]byte{4}, 32)
	store := Open(Memory())
	if err := store.Add(context.Background(), Entry{
		ID: "s1:material", Algorithm: "aes-256-gcm", Purpose: PurposeMemorySeal,
	}, material); err != nil {
		t.Fatal(err)
	}
	k, err := store.Get(context.Background(), "s1:material")
	if err != nil {
		t.Fatal(err)
	}
	got := keymaterial.Open(k.ForExport())
	got[0] = 0
	if !Holds(k, material) || !bytes.Equal(keymaterial.Open(k.ForExport()), material) {
		t.Fatal("changing the exported copy changed the key")
	}
	derived := DerivedFrom(k, func(m []byte) []byte { m[0] = 0; return m })
	if derived[0] != 0 || !Holds(k, material) {
		t.Fatal("the derivation did not get a copy")
	}
	if DerivedFrom(Key{}, func(m []byte) []byte { return m }) != nil || DerivedFrom(k, nil) != nil {
		t.Fatal("no material or no derivation gave bytes")
	}
}
