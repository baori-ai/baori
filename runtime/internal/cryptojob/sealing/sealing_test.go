package sealing_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
)

// inDate is a time while the stillAccepted untagged entry (ending 2027-06-30) is in date; afterEnd is past it.
const (
	inDate   = timeAt(0)
	afterEnd = timeAt(1)
)

type timeAt int

func (w timeAt) at() time.Time {
	if w == afterEnd {
		return time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
}

func material(t *testing.T) []byte {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func key(t *testing.T, id cryptojob.KeyID, m []byte) cryptojob.SecretKey {
	t.Helper()
	k, err := sealing.NewKey(id, m)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// legacySeal writes a value the way the sites did before the tag: nonce || AES-256-GCM(context).
func legacySeal(t *testing.T, m, plaintext, context []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(m)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	return aead.Seal(nonce, nonce, plaintext, context)
}

func bound(tenant, memory, digest, field string) []byte {
	return []byte(strings.Join([]string{tenant, memory, digest, field}, "\x00"))
}

// @obligation AC-16
func TestAC16ASealedValueStartsWithTheTagNamingItsCipherAndKey(t *testing.T) {
	ring := sealing.NewRing(key(t, "s1:env-live", material(t)))
	sealed, err := sealing.Seal(ring, inDate.at(), []byte("ada@example.com"), bound("t1", "notes", "d1", "email"))
	if err != nil {
		t.Fatal(err)
	}
	head := []byte{0xB5, 0x53, 0x01, 0x01, byte(len("s1:env-live"))}
	head = append(head, "s1:env-live"...)
	if !bytes.HasPrefix(sealed, head) || !sealing.Tagged(sealed) {
		t.Fatalf("the sealed value starts % x", sealed[:min(len(sealed), len(head))])
	}
	if len(sealed) != len(head)+12+len("ada@example.com")+16 {
		t.Fatalf("a sealed value of %d bytes is not header, nonce, ciphertext and tag", len(sealed))
	}
}

// @obligation AC-17
func TestAC17ATaggedValueOpensAndAMovedOneDoesNot(t *testing.T) {
	ring := sealing.NewRing(key(t, "s1:env-live", material(t)))
	context := bound("t1", "notes", "d1", "email")
	sealed, err := sealing.Seal(ring, inDate.at(), []byte("ada@example.com"), context)
	if err != nil {
		t.Fatal(err)
	}
	plain, opened, err := sealing.Open(inDate.at(), sealed, context, ring)
	if err != nil || string(plain) != "ada@example.com" {
		t.Fatalf("the tagged value gave %q, %v", plain, err)
	}
	if opened.Legacy || opened.Stale || opened.CipherID != 0x01 || opened.KeyID != "s1:env-live" {
		t.Fatalf("the tagged value opened as %+v", opened)
	}
	refusesMoved(t, ring, sealed)
	changed := bytes.Clone(sealed)
	changed[5] = 'S' // the key id now reads S1:env-live, which the ring does not hold
	if _, _, err := sealing.Open(inDate.at(), changed, context, ring); err == nil {
		t.Error("a value whose header was changed opened")
	}
}

func refusesMoved(t *testing.T, ring *sealing.Ring, sealed []byte) {
	t.Helper()
	moved := map[string][]byte{
		"another tenant":  bound("t2", "notes", "d1", "email"),
		"another field":   bound("t1", "notes", "d1", "phone"),
		"another subject": bound("t1", "notes", "d2", "email"),
		"another memory":  bound("t1", "deals", "d1", "email"),
	}
	for name, other := range moved {
		if _, _, err := sealing.Open(inDate.at(), sealed, other, ring); !errors.Is(err, cryptojob.ErrWrongKey) {
			t.Errorf("a value moved to %s gave %v", name, err)
		}
	}
}

// @obligation AC-17
func TestAC17AnUnknownCipherIDIsRefusedInOneActionableSentence(t *testing.T) {
	ring := sealing.NewRing(key(t, "s1:env-live", material(t)))
	sealed, err := sealing.Seal(ring, inDate.at(), []byte("x"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []byte{0x00, 0x7A, 0xFE, 0xFF} {
		unknown := bytes.Clone(sealed)
		unknown[3] = id
		_, _, err := sealing.Open(inDate.at(), unknown, nil, ring)
		if !errors.Is(err, cryptojob.ErrUnknownCipher) {
			t.Fatalf("cipher id %d gave %v", id, err)
		}
		sentence := err.Error()
		if !strings.Contains(sentence, "sealing") || !strings.Contains(sentence, "s1:env-live") ||
			!strings.Contains(sentence, "open it with a build that knows it") || strings.Count(sentence, ".") != 1 {
			t.Fatalf("cipher id %d was refused with %q", id, sentence)
		}
	}
}

// @obligation AC-18
func TestAC18ALegacyValueOpensWhileInDateAndIsSealedWithATagOnItsNextWrite(t *testing.T) {
	current, previous := material(t), material(t)
	ring := sealing.NewRing(key(t, "s1:env-live", current), key(t, "s1:env-previous", previous))
	for name, m := range map[string][]byte{"current": current, "previous": previous} {
		legacyOpensAndIsResealed(t, ring, name, m)
	}
	older := material(t)
	named := sealing.NewRing(key(t, "s1:env-live", current)).WithLegacy(nil, key(t, "s1:env-older-1", older))
	if _, opened, err := sealing.Open(inDate.at(), legacySeal(t, older, []byte("x"), nil), nil, named); err != nil ||
		opened.KeyID != "s1:env-older-1" || len(named.Legacy()) != 1 {
		t.Fatalf("a legacy value under a named legacy key gave %+v, %v", opened, err)
	}
	none := sealing.NewRing(key(t, "s1:env-live", current)).WithLegacy()
	if len(none.Legacy()) != 0 {
		t.Fatal("WithLegacy() kept legacy keys")
	}
	if _, _, err := sealing.Open(inDate.at(), legacySeal(t, current, []byte("x"), nil), nil, none); err == nil {
		t.Fatal("a ring with no legacy keys opened a legacy value")
	}
}

func legacyOpensAndIsResealed(t *testing.T, ring *sealing.Ring, name string, m []byte) {
	t.Helper()
	context := bound("t1", "notes", "d1", "email")
	old := legacySeal(t, m, []byte("ada@example.com"), context)
	plain, opened, err := sealing.Open(inDate.at(), old, context, ring)
	if err != nil || string(plain) != "ada@example.com" || !opened.Legacy || !opened.Stale {
		t.Fatalf("a legacy value under the %s key gave %q, %+v, %v", name, plain, opened, err)
	}
	again, err := sealing.Seal(ring, inDate.at(), plain, context)
	if err != nil || !sealing.Tagged(again) {
		t.Fatalf("the next write of a legacy value is not tagged: %v", err)
	}
	if _, opened, err := sealing.Open(inDate.at(), again, context, ring); err != nil || opened.Stale {
		t.Fatalf("the re-sealed value gave %+v, %v", opened, err)
	}
	legacyStaysBound(t, ring, name, old, context)
}

func legacyStaysBound(t *testing.T, ring *sealing.Ring, name string, old, context []byte) {
	t.Helper()
	if _, _, err := sealing.Open(inDate.at(), old, bound("t2", "notes", "d1", "email"), ring); err == nil {
		t.Fatalf("a legacy value under the %s key opened in another tenant", name)
	}
	if _, _, err := sealing.Open(afterEnd.at(), old, context, ring); err == nil {
		t.Fatalf("a legacy value under the %s key opened after the end date", name)
	}
}

func TestAValueOnlyALaterRingOpensIsStale(t *testing.T) {
	old, current := material(t), material(t)
	before := sealing.NewRing(key(t, "s1:env-live", old))
	sealed, err := sealing.Seal(before, inDate.at(), []byte("x"), nil)
	if err != nil {
		t.Fatal(err)
	}
	after := sealing.NewRing(key(t, "s1:env-live", current))
	if _, _, err := sealing.Open(inDate.at(), sealed, nil, after); !errors.Is(err, cryptojob.ErrWrongKey) {
		t.Fatalf("the rotated ring alone gave %v", err)
	}
	plain, opened, err := sealing.Open(inDate.at(), sealed, nil, after, before)
	if err != nil || string(plain) != "x" || !opened.Stale {
		t.Fatalf("the second ring gave %q %+v %v", plain, opened, err)
	}
	if _, _, err := sealing.Open(inDate.at(), sealed, nil); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("no ring gave %v", err)
	}
}

func TestAKeyTheCipherCannotUseIsRefused(t *testing.T) {
	for _, m := range [][]byte{nil, make([]byte, 16), make([]byte, 33)} {
		if _, err := sealing.NewKey("s1:x", m); !errors.Is(err, sealing.ErrKey) {
			t.Fatalf("a %d byte key gave %v", len(m), err)
		}
	}
	if _, err := sealing.NewKey("not a valid id", make([]byte, 32)); !errors.Is(err, sealing.ErrKey) {
		t.Fatalf("a bad id gave %v", err)
	}
	var empty *sealing.Ring
	if _, err := empty.Current(inDate.at()); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("an empty ring gave %v", err)
	}
	if _, err := empty.ByID("s1:x"); !errors.Is(err, cryptojob.ErrKeyNotFound) || empty.Legacy() != nil {
		t.Fatalf("an empty ring gave %v", err)
	}
	ring := sealing.NewRing(key(t, "s1:a", material(t)), nil)
	if _, err := ring.ByID("s1:b"); !errors.Is(err, cryptojob.ErrKeyNotFound) {
		t.Fatalf("a missing id gave %v", err)
	}
}
