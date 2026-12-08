package main

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/secrets"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

// A memory key changes through the key store's rotation, then a restart: new fields seal under the new stored key
// alone, a field sealed before the change still opens, and a memory key changed in the file source is refused at the
// next start rather than silently sealing under other bytes under the same key id.
func TestAC35ARotatedMemoryKeyInTheKeyStoreSealsAfterARestart(t *testing.T) {
	g := newSecretsGuard(t, nil)
	every := memoryKeyPeriod(t)
	g.clock.Set(time.Now().Add(-every - rotation.DefaultAnnounceLead - time.Hour))
	old, other := memoryKeys(t)
	g.put(memoryrules.KeyEnv, old)
	context := []byte("bound")
	before, _ := g.started().Sealer.SealValue("ada@example.com", context)
	g.pass(every)
	if err := g.s.crypto.Rotate(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	g.pass(rotation.DefaultAnnounceLead)
	g.s.crypto = nil
	restarted := g.started()
	rotated := currentMemoryKey(t, g.s.crypto.Store)
	after := sealed(t, restarted.Sealer)
	if opensUnder(t, rotated, after, context) != nil || opensUnder(t, storedEnvKey(t, old), after, context) == nil {
		t.Error("after the rotation a new field is not sealed under the rotated key alone")
	}
	if opened, err := restarted.Sealer.OpenValue(before, context); opened != "ada@example.com" || err != nil {
		t.Errorf("a field sealed before the rotation gave %v %v", opened, err)
	}
	g.put(memoryrules.KeyEnv, other)
	g.pass(secrets.Cache)
	g.s.crypto = nil
	if _, err := startCrypto(t.Context(), &g.s); err == nil || !strings.Contains(err.Error(), string(envimport.LiveID)) {
		t.Errorf("a memory key changed in the file source gave %v", err)
	}
	g.clean(old, other)
}

// memoryKeyPeriod is the shipped suite's memory key change period.
func memoryKeyPeriod(t *testing.T) time.Duration {
	t.Helper()
	shipped, err := suite.Load()
	if err != nil {
		t.Fatal(err)
	}
	return shipped.Rotation.MemoryKey
}

// currentMemoryKey is the one current memory key of a key store, which must be one its rotation made.
func currentMemoryKey(t *testing.T, store keystore.Store) keystore.Key {
	t.Helper()
	current, err := store.Current(t.Context(), keystore.PurposeMemorySeal, time.Now())
	if err != nil || len(current) != 1 || current[0].ID == envimport.LiveID {
		t.Fatalf("after the rotation the current memory key is %+v, %v", current, err)
	}
	return current[0]
}

// started starts the guard's cryptography on its key folder, then its live memory store.
func (g *secretsGuard) started() *memorystep.Store {
	g.t.Helper()
	if _, err := startCrypto(g.t.Context(), &g.s); err != nil {
		g.t.Fatal(err)
	}
	store, err := memoryOf(g.s)
	if err != nil {
		g.t.Fatal(err)
	}
	return store
}

// storedEnvKey is the key store key envimport makes of an environment memory key: its bytes under s1:env-live.
func storedEnvKey(t *testing.T, root string) keystore.Key {
	t.Helper()
	material, _ := hex.DecodeString(root)
	store := keystore.Open(keystore.Memory())
	if _, err := envimport.Import(t.Context(), store, func(name string) string {
		if name == memoryrules.KeyEnv {
			return root
		}
		return ""
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	k, err := store.Get(t.Context(), envimport.LiveID)
	if err != nil || !keystore.Holds(k, material) {
		t.Fatalf("the stored environment key: %v", err)
	}
	return k
}

func sealed(t *testing.T, sealer *memoryrules.Sealer) string {
	t.Helper()
	text, err := sealer.SealValue("bo@example.com", []byte("bound"))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// opensUnder opens a sealed value with a sealer over the one key store key given.
func opensUnder(t *testing.T, k keystore.Key, text string, context []byte) error {
	t.Helper()
	secret, err := k.Secret(time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = memoryrules.NewKeyed(sealing.NewRing(secret), rand.Reader).OpenValue(text, context)
	return err
}

func TestAC41ATicketAndARunInputFromBeforeAMemoryKeyRotationStillOpenAfterIt(t *testing.T) {
	g := newSecretsGuard(t, nil)
	old, current := memoryKeys(t)
	g.put(memoryrules.KeyEnv, old)
	g.s.kept = &kept{kind: embedded.Name}
	keys, err := ticketKeys(g.s)
	if err != nil {
		t.Fatal(err)
	}
	ref := tickets.Ref{RunID: "run_1", Path: "verify", Attempt: 1, Deadline: g.clock.Now().Add(time.Hour)}
	token := tickets.Token(keys()[0], ref)
	inputs, err := inputRotation(g.s, func(k memoryrules.Keys) []byte { return k.Input })
	if err != nil {
		t.Fatal(err)
	}
	sealer, _ := memoryrules.NewRotating(inputs, rand.Reader)
	input, _ := sealer.SealValue(map[string]any{"orderId": "o-1"}, []byte("run_1"))
	g.put(memoryrules.KeyEnv, current)
	g.put(memoryrules.PreviousKeyEnv, old)
	g.pass(secrets.Cache)
	if len(keys()) != 2 {
		t.Fatalf("after the rotation there are %d ticket keys", len(keys()))
	}
	if opened, err := tickets.OpenUnder(keys(), token, g.clock.Now()); err != nil || opened.RunID != ref.RunID {
		t.Errorf("the ticket gave %+v %v", opened, err)
	}
	if opened, err := sealer.OpenValue(input, []byte("run_1")); err != nil || opened == nil {
		t.Errorf("the run input gave %v %v", opened, err)
	}
	g.clean(old, current)
}
