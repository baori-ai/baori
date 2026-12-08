package mailconfirm_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
)

func tagLink() mailconfirm.Link {
	return mailconfirm.Link{
		ID: "l1", Approval: "a1", Run: "r1", To: "ann@example.com", Title: "Refund",
		Revision: 1, Expires: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
	}
}

func tagLinks(t *testing.T, key []byte) *mailconfirm.Links {
	t.Helper()
	links, err := mailconfirm.NewLinks(key)
	if err != nil {
		t.Fatal(err)
	}
	return links
}

func tokenBytes(t *testing.T, token string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// @obligation AC-16
func TestAC16ALinkTokenIsWrittenWithTheSealedFormatTag(t *testing.T) {
	token, err := tagLinks(t, bytes.Repeat([]byte{3}, mailconfirm.KeySize)).Seal(tagLink())
	if err != nil {
		t.Fatal(err)
	}
	head := append([]byte{0xB5, 0x53, 0x01, 0x01, byte(len(mailconfirm.LinkKeyID))}, mailconfirm.LinkKeyID...)
	if raw := tokenBytes(t, token); !bytes.HasPrefix(raw, head) {
		t.Fatalf("a link token starts % x", raw[:min(len(raw), len(head))])
	}
}

// @obligation AC-17
func TestAC17ATaggedLinkOpensAndAnUnknownCipherOrAnotherKeyIsRefused(t *testing.T) {
	key := bytes.Repeat([]byte{3}, mailconfirm.KeySize)
	links := tagLinks(t, key)
	token, err := links.Seal(tagLink())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := links.Open(token); err != nil || got != tagLink() {
		t.Fatalf("the tagged link gave %+v, %v", got, err)
	}
	raw := tokenBytes(t, token)
	raw[3] = 0x7A
	if _, err := links.Open(base64.RawURLEncoding.EncodeToString(raw)); !errors.Is(err, mailconfirm.ErrLink) {
		t.Fatalf("an unknown cipher id gave %v", err)
	}
	other := tagLinks(t, bytes.Repeat([]byte{4}, mailconfirm.KeySize))
	if _, err := other.Open(token); !errors.Is(err, mailconfirm.ErrLink) {
		t.Fatalf("a link opened under another runtime's key: %v", err)
	}
}

// @obligation AC-18
func TestAC18ALegacyLinkTokenStillOpensAndNewTokensAreTagged(t *testing.T) {
	key := bytes.Repeat([]byte{3}, mailconfirm.KeySize)
	plain, _ := json.Marshal(tagLink())
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce)
	legacy := base64.RawURLEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, nil))
	links := tagLinks(t, key)
	if got, err := links.Open(legacy); err != nil || got != tagLink() {
		t.Fatalf("a legacy link token gave %+v, %v", got, err)
	}
	token, err := links.Seal(tagLink())
	if err != nil || !sealing.Tagged(tokenBytes(t, token)) {
		t.Fatalf("a new token is not tagged: %v", err)
	}
	if _, err := links.Open("!not base64"); !errors.Is(err, mailconfirm.ErrLink) {
		t.Fatalf("a token that is not base64 gave %v", err)
	}
}
