package memory_test

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// tenantKey is a record key with a tenant, so a value can be moved between tenants.
func tenantKey(tenant, digest string) wire.Key {
	key := memory.KeyOf(notes, customer, digest)
	key.Tenant = tenant
	return key
}

// sealedField gives the raw bytes of the sealed email field of a body.
func sealedField(t *testing.T, body wire.Body) []byte {
	t.Helper()
	text, _ := body.Fields[email].(string)
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// legacyField seals a value the way seal.go did before the tag: nonce || AES-256-GCM, bound to the field alone.
func legacyField(t *testing.T, key []byte, value any, wkey wire.Key, field string) string {
	t.Helper()
	plain, _ := json.Marshal(value)
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	context := []byte(strings.Join([]string{wkey.Tenant, wkey.Memory, wkey.SubjectDigest, field}, "\x00"))
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, context))
}

// @obligation AC-16
func TestAC16AMemoryFieldIsWrittenWithTheSealedFormatTag(t *testing.T) {
	key := tenantKey("t1", "abc")
	sealed, err := sealer(t, sessionKey(t)).Seal(personalBody(), key, map[string]bool{email: true})
	if err != nil {
		t.Fatal(err)
	}
	raw := sealedField(t, sealed)
	head := append([]byte{0xB5, 0x53, 0x01, 0x01, byte(len(memory.LiveKeyID))}, memory.LiveKeyID...)
	if !strings.HasPrefix(string(raw), string(head)) {
		t.Fatalf("a memory field starts % x", raw[:min(len(raw), len(head))])
	}
}

// @obligation AC-17
func TestAC17AMemoryFieldMovedToAnotherTenantOrFieldOrWithAnUnknownCipherIsRefused(t *testing.T) {
	s := sealer(t, sessionKey(t))
	key := tenantKey("t1", "abc")
	sealed, err := s.Seal(personalBody(), key, map[string]bool{email: true})
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := s.Open(sealed, key); err != nil || opened.Fields[email] != personalBody().Fields[email] {
		t.Fatalf("the tagged field gave %v, %v", opened.Fields, err)
	}
	if _, err := s.Open(sealed, tenantKey("t2", "abc")); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("a field moved to another tenant gave %v", err)
	}
	text := sealed.Fields[email].(string)
	if _, err := s.OpenValue(text, []byte("t1\x00notes\x00abc\x00phone")); !errors.Is(err, memory.ErrKey) {
		t.Fatalf("a field moved to another field gave %v", err)
	}
	raw := sealedField(t, sealed)
	raw[3] = 0x7A
	_, err = s.OpenValue(base64.StdEncoding.EncodeToString(raw), []byte("t1\x00notes\x00abc\x00email"))
	if !errors.Is(err, cryptojob.ErrUnknownCipher) || !strings.Contains(err.Error(), "a build that knows it") {
		t.Fatalf("an unknown cipher id gave %v", err)
	}
}

// @obligation AC-18
func TestAC18ALegacyMemoryFieldOpensAndIsSealedWithATagOnItsNextWrite(t *testing.T) {
	old, current := sessionKey(t), sessionKey(t)
	secrets := rotatingEnv{memory.KeyEnv: hex.EncodeToString(current), memory.PreviousKeyEnv: hex.EncodeToString(old)}
	s, err := memory.NewRotating(liveRotation(secrets), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := tenantKey("t1", "abc")
	for name, under := range map[string][]byte{"current": current, "previous": old} {
		want := personalBody().Fields[email]
		body := wire.Body{Fields: map[string]any{email: legacyField(t, under, want, key, email)}}
		body.Envelope.Sealed = []string{email}
		opened, err := s.Open(body, key)
		if err != nil || opened.Fields[email] != want {
			t.Fatalf("a legacy field under the %s key gave %v, %v", name, opened.Fields, err)
		}
		rewritten, err := s.Seal(opened, key, map[string]bool{email: true})
		if err != nil || !sealing.Tagged(sealedField(t, rewritten)) {
			t.Fatalf("the next write of a legacy field under the %s key is not tagged: %v", name, err)
		}
	}
}

func TestATaggedFieldSealedBeforeARotationOpensUnderThePreviousKey(t *testing.T) {
	old, current := sessionKey(t), sessionKey(t)
	secrets := rotatingEnv{memory.KeyEnv: hex.EncodeToString(old)}
	s, err := memory.NewRotating(liveRotation(secrets), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.SealValue("ada@example.com", []byte("bound"))
	if err != nil {
		t.Fatal(err)
	}
	secrets[memory.KeyEnv] = hex.EncodeToString(current)
	secrets[memory.PreviousKeyEnv] = hex.EncodeToString(old)
	if opened, err := s.OpenValue(before, []byte("bound")); opened != "ada@example.com" || err != nil {
		t.Fatalf("a tagged field from before the rotation gave %v, %v", opened, err)
	}
}
