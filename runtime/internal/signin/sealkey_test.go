package signin

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/memory"
)

// A sign-in seals under its own key id, never the memory key's: its key is derived for sign-ins (one material per key
// id).
func TestASignInSealsUnderItsOwnKeyIDNotTheMemoryKeys(t *testing.T) {
	s, err := New(Config{Key: bytes.Repeat([]byte{3}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	text, err := s.sealer.SealValue("refresh", []byte("row"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(SealKeyID)) || bytes.Contains(raw, []byte(memory.LiveKeyID)) {
		t.Fatal("the sign-in sealer named the memory key id")
	}
	if opened, err := s.sealer.OpenValue(text, []byte("row")); err != nil || opened != "refresh" {
		t.Fatalf("open gave %v %v", opened, err)
	}
}
