package testenv

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
)

// hkdfOf is the HKDF-SHA256 derivation the store must use, from the standard library.
func hkdfOf(t *testing.T, secret []byte, label string) []byte {
	t.Helper()
	key, err := hkdf.Key(sha256.New, secret, nil, label, 32)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// hmacOf is the old derivation: HMAC-SHA256(secret, label).
func hmacOf(secret []byte, label string) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

// writeOldHeld writes a held message the way held.go did before the move: nonce || AES-256-GCM under the HMAC
// derived key, bound to the id.
func writeOldHeld(t *testing.T, dir string, secret []byte, at time.Time, held Held) (string, string) {
	t.Helper()
	held.ID = strconv.FormatInt(at.Unix(), 10) + "-00112233aabbccdd"
	held.At = at.UTC()
	plain, _ := json.Marshal(held)
	block, _ := aes.NewCipher(hmacOf(secret, heldLabel))
	aead, _ := cipher.NewGCM(block)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	folder := filepath.Join(dir, day(at))
	if err := os.MkdirAll(folder, dirMode); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, held.ID+heldSuffix)
	if err := os.WriteFile(path, aead.Seal(nonce, nonce, plain, []byte(held.ID)), fileMode); err != nil {
		t.Fatal(err)
	}
	return held.ID, path
}

// openByTag opens a tagged held file with the HKDF key, following sealed-format.md.
func openByTag(t *testing.T, sealed, key []byte, id string) []byte {
	t.Helper()
	l := int(sealed[4])
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	ad := append(append([]byte(nil), sealed[:5+l]...), id...)
	plain, err := aead.Open(nil, sealed[5+l:5+l+12], sealed[5+l+12:], ad)
	if err != nil {
		t.Fatalf("the held file does not open under the HKDF key: %v", err)
	}
	return plain
}

// checkResealed holds the file at path to be tagged under the HKDF key and to open under it.
func checkResealed(t *testing.T, path string, secret []byte, id string) {
	t.Helper()
	resealed, err := os.ReadFile(path) //nolint:gosec // the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	if !sealing.Tagged(resealed) || string(resealed[5:5+int(resealed[4])]) != string(heldKeyID) {
		t.Fatal("the message was not sealed again, tagged under the HKDF key")
	}
	var again Held
	if err := json.Unmarshal(openByTag(t, resealed, hkdfOf(t, secret, heldLabel), id), &again); err != nil ||
		again.Connection != "c1" {
		t.Fatalf("the re-sealed message reads %+v, %v", again, err)
	}
}

// @obligation AC-10
func TestAC10AHeldMessageUnderTheOldHMACDerivationOpensAndIsResealedUnderHKDF(t *testing.T) {
	secret, now := bytes.Repeat([]byte{5}, 32), time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := NewStore(dir, secret, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	id, path := writeOldHeld(t, dir, secret, now, Held{Connection: "c1", Reason: ReasonOutsideReach})
	held, err := store.Get(id)
	if err != nil || held.Connection != "c1" || held.ID != id {
		t.Fatalf("a message held under the old derivation gave %+v, %v", held, err)
	}
	checkResealed(t, path, secret, id)
	if held, err := store.Get(id); err != nil || held.Connection != "c1" {
		t.Fatalf("the re-sealed message gave %+v, %v", held, err)
	}
}

func TestAC10TheStoreDerivesItsKeysWithHKDFAndTheOldFormRetiresOnItsEndDate(t *testing.T) {
	secret := bytes.Repeat([]byte{6}, 32)
	for _, label := range []string{heldLabel, connLabel} {
		got, err := derived(secret, label)
		if err != nil || !bytes.Equal(got, hkdfOf(t, secret, label)) || bytes.Equal(got, hmacOf(secret, label)) {
			t.Fatalf("the %q key is not HKDF-SHA256: %v", label, err)
		}
	}
	after := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := NewStore(dir, secret, func() time.Time { return after })
	if err != nil {
		t.Fatal(err)
	}
	conn := hmac.New(sha256.New, hkdfOf(t, secret, connLabel))
	conn.Write([]byte("mail"))
	if store.ConnectionID("mail") != hex.EncodeToString(conn.Sum(nil)[:8]) {
		t.Fatal("the connection id is not a mac under the HKDF connection key")
	}
	id, _ := writeOldHeld(t, dir, secret, after, Held{Connection: "c1"})
	if _, err := store.Get(id); !errors.Is(err, ErrSealed) {
		t.Fatalf("a message under the old derivation opened after the end date: %v", err)
	}
}

// @obligation AC-16
func TestAC16AHeldMessageIsWrittenWithTheSealedFormatTag(t *testing.T) {
	secret, now := bytes.Repeat([]byte{5}, 32), time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := NewStore(dir, secret, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.Put(Held{Connection: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := os.ReadFile(filepath.Join(dir, day(now), id+heldSuffix)) //nolint:gosec // the test's temp folder
	if err != nil {
		t.Fatal(err)
	}
	head := append([]byte{0xB5, 0x53, 0x01, 0x01, byte(len(heldKeyID))}, heldKeyID...)
	if !bytes.HasPrefix(sealed, head) {
		t.Fatalf("a held message starts % x", sealed[:min(len(sealed), len(head))])
	}
	moved := filepath.Join(dir, day(now), "1790000000-ffffffffffffffff"+heldSuffix)
	if err := os.WriteFile(moved, sealed, fileMode); err != nil { //nolint:gosec // the test's temp folder
		t.Fatal(err)
	}
	if _, err := store.Get("1790000000-ffffffffffffffff"); !errors.Is(err, ErrSealed) {
		t.Fatalf("a held message moved to another id opened: %v", err)
	}
}

func TestTheHeldStoreFailsClosedWhenItsKeysCannotBeUsed(t *testing.T) {
	if _, err := derived(nil, heldLabel); err == nil {
		t.Fatal("an empty secret was derived from")
	}
	if _, err := newHeldCipher(bytes.Repeat([]byte{5}, 32), []byte("short")); err == nil {
		t.Fatal("a short sealing key was used")
	}
	if _, err := newHeldCipher(nil, bytes.Repeat([]byte{5}, 32)); err == nil {
		t.Fatal("an empty secret gave an old key")
	}
	checkBrokenStore(t)
	path := filepath.Join(t.TempDir(), "gone", "x.held")
	secret := bytes.Repeat([]byte{5}, 32)
	store, err := NewStore(t.TempDir(), secret, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	store.reseal(path, time.Now(), []byte("{}"), "x")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a re-seal into a missing folder left %v", err)
	}
	if got := store.aead.Seal(nil, nil, []byte("x"), nil); !sealing.Tagged(got) {
		t.Fatal("the store's cipher did not seal tagged")
	}
}

// checkBrokenStore holds a store whose ring has no key to name no connection, seal nothing and hold nothing.
func checkBrokenStore(t *testing.T) {
	t.Helper()
	broken := &Store{dir: t.TempDir(), aead: heldCipher{ring: sealing.NewRing(nil)}, now: time.Now}
	if broken.ConnectionID("mail") != "" || broken.Reference("x") != "" {
		t.Fatal("a store with no connection key named a connection")
	}
	if got := broken.aead.Seal([]byte("d"), nil, []byte("x"), nil); string(got) != "d" {
		t.Fatalf("a ring with no key sealed %q", got)
	}
	if _, err := broken.Put(Held{}); err == nil {
		t.Fatal("a ring with no key held a message")
	}
	broken.reseal(filepath.Join(t.TempDir(), "gone", "x.held"), time.Now(), []byte("{}"), "x")
}
