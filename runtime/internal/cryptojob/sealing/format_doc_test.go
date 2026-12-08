package sealing_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
)

// formatDoc is the published sealed format, the only thing the decoder below follows.
const formatDoc = "../../../../packages/contract/crypto/sealed-format.md"

// decodeByTheDocument opens a sealed value following the steps of sealed-format.md, "Opening a value, step by step",
// with nothing but the key, the caller's context and the standard library's AES-256-GCM. The steps, in order:
//  1. at least 5 bytes, starting 0xB5 0x53 0x01;
//  2. the cipher id at byte 3, where the table names 0x01 aes-256-gcm with a 12-byte nonce;
//  3. L at byte 4, 1..32, and the key id the next L bytes;
//  5. the nonce, then the ciphertext with its tag;
//  6. the additional data: bytes 0 to 4+L, then the caller's context;
//  7. open with the key, the nonce and the additional data.
func decodeByTheDocument(t *testing.T, value, key, context []byte) []byte {
	t.Helper()
	if len(value) < 5 || !bytes.HasPrefix(value, []byte{0xB5, 0x53, 0x01}) {
		t.Fatal("the value has no format version 1 tag")
	}
	if value[3] != 0x01 {
		t.Fatalf("cipher id %#x is not in the table", value[3])
	}
	l := int(value[4])
	if l == 0 || l > 32 {
		t.Fatalf("a key id length of %d", l)
	}
	keyID := string(value[5 : 5+l])
	nonce, body := value[5+l:5+l+12], value[5+l+12:]
	ad := append(append([]byte(nil), value[:5+l]...), context...)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := aead.Open(nil, nonce, body, ad)
	if err != nil {
		t.Fatalf("the value under key %s does not open by the document: %v", keyID, err)
	}
	if keyID != string(memory.LiveKeyID) {
		t.Fatalf("the value names key %s", keyID)
	}
	return plain
}

// @obligation AC-19
func TestAC19ARealSealedValueDecodesFollowingOnlySealedFormatMD(t *testing.T) {
	doc, err := os.ReadFile(formatDoc)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"`0xB5 0x53`", "Format version: `0x01`", "| `0x01` | aes-256-gcm |",
		"12-byte nonce", "bytes 0 to 4+L", "followed directly by", "the caller's context",
	} {
		if !strings.Contains(string(doc), line) {
			t.Fatalf("sealed-format.md no longer says %q, so the decoder no longer follows it", line)
		}
	}
	key := bytes.Repeat([]byte{0x2A}, 32)
	sealer, err := memory.NewSealer(key, strings.NewReader(strings.Repeat("r", 64)))
	if err != nil {
		t.Fatal(err)
	}
	context := []byte("tenant\x00notes\x00digest\x00email")
	text, err := sealer.SealValue("ada@example.com", context)
	if err != nil {
		t.Fatal(err)
	}
	value, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	if plain := decodeByTheDocument(t, value, key, context); string(plain) != `"ada@example.com"` {
		t.Fatalf("the document decoded %q", plain)
	}
}
