package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/internal/memorykeys"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
)

func digestOf(k memoryrules.Keys) []byte { return k.Digest }

// @obligation AC-6
// TestAMemoryKeyThatDerivesNothingIsRefusedNotPanicked proves the guard's key derivations give the derivation's
// refusal as an error, never a panic: a store over an empty key, and a pair or list holding one.
func TestAMemoryKeyThatDerivesNothingIsRefusedNotPanicked(t *testing.T) {
	if _, err := memorykeys.SealedUnder(&memorystep.Store{}, nil); !errors.Is(err, memoryrules.ErrEmptyKey) {
		t.Fatalf("an empty memory key gave %v", err)
	}
	if live, before, err := memorykeys.Pair(digestOf, nil, nil, nil); !errors.Is(err, memoryrules.ErrEmptyKey) ||
		live != nil || before != nil {
		t.Fatalf("an empty live key gave %v", err)
	}
	if _, err := memorykeys.Labelled(digestOf, [][]byte{bytes.Repeat([]byte{1}, 32), nil}); !errors.Is(err,
		memoryrules.ErrEmptyKey) {
		t.Fatalf("an empty key in the list gave %v", err)
	}
}

// @obligation AC-6
// TestKeyPairGivesTheLiveAndThePreviousKeyOrTheReadError proves the pair of a live and a previous root, a live root
// alone, and a previous root whose read failed, which keeps the live key and passes the read error on.
func TestKeyPairGivesTheLiveAndThePreviousKeyOrTheReadError(t *testing.T) {
	live, previous := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	want, before := memorytest.Derive(t, live).Digest, memorytest.Derive(t, previous).Digest
	got, gotBefore, err := memorykeys.Pair(digestOf, live, previous, nil)
	if err != nil || !bytes.Equal(got, want) || !bytes.Equal(gotBefore, before) {
		t.Fatalf("a live and a previous root gave %v", err)
	}
	read := errors.New("the previous key could not be read")
	got, gotBefore, err = memorykeys.Pair(digestOf, live, previous, read)
	if !errors.Is(err, read) || !bytes.Equal(got, want) || gotBefore != nil {
		t.Fatalf("a failed previous read gave %v", err)
	}
}

// @obligation AC-6
// TestOlderDigestsGivesTheDigestKeyOfEachOlderMemoryKey proves the digest keys of BAORI_MEMORY_KEYS_OLDER, in order.
func TestOlderDigestsGivesTheDigestKeyOfEachOlderMemoryKey(t *testing.T) {
	first, second := bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{4}, 32)
	older := base64.StdEncoding.EncodeToString(first) + "," + base64.StdEncoding.EncodeToString(second)
	env := func(name string) string {
		if name == memoryrules.OlderKeysEnv {
			return older
		}
		return ""
	}
	got, err := olderDigests(serving{env: env})()
	if err != nil || len(got) != 2 || !bytes.Equal(got[0], memorytest.Derive(t, first).Digest) ||
		!bytes.Equal(got[1], memorytest.Derive(t, second).Digest) {
		t.Fatalf("the older keys gave %d digest keys, %v", len(got), err)
	}
}

// @obligation AC-6
// TestALiveGuardWithAnEmptyMemoryKeyOrABadOlderKeyIsRefusedNotPanicked proves the two other refusal paths of the
// guard's memory keys: a live store whose cryptography started but whose memory key is empty, and an older key list
// holding an entry that is not a key. Each gives an error and nothing derived.
func TestALiveGuardWithAnEmptyMemoryKeyOrABadOlderKeyIsRefusedNotPanicked(t *testing.T) {
	settings := map[string]string{
		memoryrules.KeyEnv: hex.EncodeToString(rootOf(0xb)), "BAORI_HELD_DIR": t.TempDir(),
	}
	s := serving{options: serveOptions{Mode: engine.ModeLive}, env: func(name string) string { return settings[name] }}
	if store, err := rotatingUnder(s, &memorystep.Store{}, nil); !errors.Is(err, memoryrules.ErrEmptyKey) ||
		store != nil {
		t.Fatalf("an empty live memory key gave %v", err)
	}
	settings[memoryrules.OlderKeysEnv] = "not-a-key"
	if got, err := olderDigests(s)(); err == nil || got != nil {
		t.Fatalf("an older key that is not a key gave %d digest keys, %v", len(got), err)
	}
}
