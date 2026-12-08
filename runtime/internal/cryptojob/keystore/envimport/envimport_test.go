package envimport_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/envimport"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/keystoretest"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// legacySeal seals as the memory sealer did before the sealed-format header: nonce || AES-256-GCM, the context as
// additional data.
func legacySeal(t *testing.T, key, plaintext, context []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	return aead.Seal(nonce, nonce, plaintext, context)
}

// @obligation AC-33
//
//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestAC33TheEnvironmentKeysAreImportedOnceAndOldDataStillOpens(t *testing.T) {
	ctx := context.Background()
	live, previous := keystoretest.Material(t), keystoretest.Material(t)
	older1, older2 := keystoretest.Material(t), keystoretest.Material(t)
	secret := env(map[string]string{
		memory.KeyEnv:         hex.EncodeToString(live),
		memory.PreviousKeyEnv: hex.EncodeToString(previous),
		memory.OlderKeysEnv:   hex.EncodeToString(older1) + ", " + hex.EncodeToString(older2),
	})
	dir := filepath.Join(t.TempDir(), "keys")
	now := time.Now().UTC()
	want := []cryptojob.KeyID{"s1:env-live", "s1:env-previous", "s1:env-older-1", "s1:env-older-2"}
	for start := range 2 {
		folder, err := filestore.New(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := envimport.Import(ctx, keystore.Open(folder), secret, now.Add(time.Duration(start)*time.Hour))
		if err != nil {
			t.Fatalf("AC-33 start %d: %v", start+1, err)
		}
		added, skipped := got.Added, got.Skipped
		if start == 1 {
			added, skipped = skipped, added
		}
		if !slices.Equal(added, want) || len(skipped) != 0 {
			t.Fatalf("AC-33 start %d added %v and skipped %v", start+1, got.Added, got.Skipped)
		}
	}
	folder, _ := filestore.New(dir)
	s := keystore.Open(folder)
	if err := folder.Check(want); err != nil {
		t.Fatalf("AC-33 the imported keys are not in the folder: %v", err)
	}
	entries, err := s.List(ctx, keystore.PurposeMemorySeal)
	if err != nil || len(entries) != 4 {
		t.Fatalf("AC-33 the store lists %v, %v", entries, err)
	}
	for _, e := range entries {
		if !e.ValidFrom.Equal(now) || e.Algorithm != envimport.Algorithm {
			t.Fatalf("AC-33 a second start changed %s: %v", e.ID, e.ValidFrom)
		}
	}
	ring := keystore.Ring(s, keystore.PurposeMemorySeal)
	if k, err := ring.Current(now); err != nil || k.ID() != envimport.LiveID {
		t.Fatalf("AC-33 the current memory key is %v, %v", k, err)
	}
	for _, key := range [][]byte{live, previous, older2} {
		sealed := legacySeal(t, key, []byte("personal"), []byte("tenant|memory|field"))
		opened, info, err := cryptojob.Open(ring, now, sealed, []byte("tenant|memory|field"))
		if err != nil || string(opened) != "personal" || !info.Legacy {
			t.Fatalf("AC-33 a value sealed before the import does not open: %v %v", info, err)
		}
	}
	sealed, err := cryptojob.Seal(ring, now, []byte("personal"), []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}
	if opened, info, err := cryptojob.Open(ring, now, sealed, []byte("ctx")); err != nil ||
		string(opened) != "personal" || info.KeyID != envimport.LiveID {
		t.Fatalf("AC-33 a new value under the imported live key: %v %v", info, err)
	}
}

// @obligation AC-33
func TestAC33ADifferentKeyUnderAnImportedIDStopsStartUp(t *testing.T) {
	ctx := context.Background()
	s := keystore.Open(keystore.Memory())
	first, second := keystoretest.Material(t), keystoretest.Material(t)
	if _, err := envimport.Import(ctx, s, env(map[string]string{memory.KeyEnv: hex.EncodeToString(first)}),
		time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := envimport.Import(ctx, s, env(map[string]string{memory.KeyEnv: hex.EncodeToString(second)}), time.Now())
	if !errors.Is(err, envimport.ErrDifferent) || !strings.Contains(err.Error(), "s1:env-live") ||
		strings.Count(strings.TrimSuffix(err.Error(), "."), ". ") > 0 {
		t.Fatalf("AC-33 a different key under s1:env-live: %v", err)
	}
	keystoretest.NoMaterial(t, err, first)
	keystoretest.NoMaterial(t, err, second)
}

// @obligation AC-34
func TestAC34NoImportFailureHoldsKeyMaterial(t *testing.T) {
	ctx := context.Background()
	s := keystore.Open(keystore.Memory())
	if got, err := envimport.Import(ctx, s, env(nil), time.Now()); err != nil || len(got.Added) != 0 {
		t.Fatalf("AC-34 nothing to import gave %v, %v", got, err)
	}
	good := hex.EncodeToString(keystoretest.Material(t))
	for name, values := range map[string]map[string]string{
		"live":     {memory.KeyEnv: "not-a-key-0123"},
		"previous": {memory.KeyEnv: good, memory.PreviousKeyEnv: "not-a-key-0123"},
		"older":    {memory.KeyEnv: good, memory.OlderKeysEnv: good + ",not-a-key-0123"},
	} {
		_, err := envimport.Import(ctx, s, env(values), time.Now())
		if err == nil || strings.Contains(err.Error(), "not-a-key-0123") || strings.Contains(err.Error(), good) {
			t.Fatalf("AC-34 a bad %s key: %v", name, err)
		}
	}
	if envimport.OlderID(3) != "s1:env-older-3" {
		t.Fatal("AC-33 the older ids")
	}
}

// failing is a store whose Add fails for a reason other than an existing id.
type failing struct{ keystore.Store }

var errDown = errors.New("the key store is down")

func (failing) Add(context.Context, keystore.Entry, []byte) error { return errDown }

type lost struct{ keystore.Store }

func (lost) Add(context.Context, keystore.Entry, []byte) error { return keystore.ErrKeyExists }
func (lost) Get(context.Context, cryptojob.KeyID) (keystore.Key, error) {
	return keystore.Key{}, errDown
}

// @obligation AC-33
func TestAC33AStoreFailureStopsTheImport(t *testing.T) {
	secret := env(map[string]string{memory.KeyEnv: hex.EncodeToString(keystoretest.Material(t))})
	for _, s := range []keystore.Store{failing{}, lost{}} {
		if _, err := envimport.Import(context.Background(), s, secret, time.Now()); !errors.Is(err, errDown) {
			t.Fatalf("AC-33 a failing store: %v", err)
		}
	}
}
