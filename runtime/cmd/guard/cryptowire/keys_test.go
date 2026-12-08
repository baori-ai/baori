package cryptowire

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

func TestTheMemoryRingSealsUnderTheStoredKeyAndOpensLegacyUnderTheDerivedOne(t *testing.T) {
	env := map[string]string{
		memory.KeyEnv: hexKey(1), memory.PreviousKeyEnv: hexKey(2), memory.OlderKeysEnv: hexKey(3) + "," + hexKey(4),
	}
	w := started(t, Config{Env: envOf(env)})
	ring := w.MemoryRing()
	sealed, err := sealing.Seal(ring, time.Now(), []byte(`"hello"`), []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}
	plain, opened, err := sealing.Open(time.Now(), sealed, []byte("ctx"), ring)
	if err != nil || string(plain) != `"hello"` || opened.KeyID != liveID {
		t.Fatalf("open gave %q %+v %v", plain, opened, err)
	}
	legacy := ring.Legacy()
	want := []cryptojob.KeyID{
		"s1:env-live.legacy", "s1:env-previous.legacy", "s1:env-older-1.legacy",
		"s1:env-older-2.legacy",
	}
	if len(legacy) != len(want) {
		t.Fatalf("legacy keys %d, want %d", len(legacy), len(want))
	}
	for i, k := range legacy {
		if k.ID() != want[i] {
			t.Fatalf("legacy key %d is %s, want %s", i, k.ID(), want[i])
		}
	}
	env[memory.PreviousKeyEnv] = ""
	if got := len(w.MemoryRing().Legacy()); got != 3 {
		t.Fatalf("with no previous key, %d legacy keys, want 3", got)
	}
	if environmentRoots(envOf(nil)) != nil {
		t.Fatal("no live key gave roots")
	}
}

func TestDigestKeysComeFromTheEnvironmentOrThroughDerived(t *testing.T) {
	env := map[string]string{memory.KeyEnv: hexKey(1), memory.PreviousKeyEnv: hexKey(2), memory.OlderKeysEnv: hexKey(3)}
	w := started(t, Config{Env: envOf(env)})
	for id, root := range map[cryptojob.KeyID]string{
		liveID: hexKey(1), "s1:env-previous": hexKey(2), "s1:env-older-1": hexKey(3),
	} {
		raw, _ := hex.DecodeString(root)
		got, err := w.DigestKey(id)
		if err != nil || !bytes.Equal(got, memorytest.Derive(t, raw).Digest) {
			t.Fatalf("digest key of %s: %v", id, err)
		}
	}
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("an unknown key gave %v", err)
	}
	w.Derived = func(k keystore.Key, derive func([]byte) []byte) []byte { return derive([]byte(k.ID)) }
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("a key the store lacks gave %v", err)
	}
	got, err := w.DigestKey("s1:env-older-1")
	if err != nil || got == nil {
		t.Fatalf("older key through the environment: %v", err)
	}
	w.Derived = func(keystore.Key, func([]byte) []byte) []byte { return nil }
	if _, err := w.DigestKey(liveID); err != nil {
		t.Fatalf("the live key: %v", err)
	}
}

func TestDigestKeyOfAStoreKeyGoesThroughDerived(t *testing.T) {
	w := started(t, Config{})
	material := bytes.Repeat([]byte{9}, 32)
	if err := w.Store.Add(context.Background(), keystore.Entry{
		ID: "s1:made", Algorithm: "aes-256-gcm", Purpose: keystore.PurposeMemorySeal,
	}, material); err != nil {
		t.Fatal(err)
	}
	w.Derived = func(_ keystore.Key, derive func([]byte) []byte) []byte { return derive(material) }
	got, err := w.DigestKey("s1:made")
	if err != nil || !bytes.Equal(got, memorytest.Derive(t, material).Digest) {
		t.Fatalf("store key digest: %v", err)
	}
	w.Derived = func(keystore.Key, func([]byte) []byte) []byte { return nil }
	if _, err := w.DigestKey("s1:made"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("no derivation gave %v", err)
	}
}
