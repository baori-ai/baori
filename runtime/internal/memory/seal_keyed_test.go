package memory_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/sealing"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The memory sealer over a key store ring tags each value with the id of exactly the bytes it sealed under, and a
// sealer with its own ids never names the memory key's id (one material per key id).
func TestAKeyedSealerTagsTheRingKeyAndAnInputSealerItsOwnID(t *testing.T) {
	key, err := sealing.NewKey("s1:abcdef", bytes.Repeat([]byte{5}, 32))
	if err != nil {
		t.Fatal(err)
	}
	keyed := memory.NewKeyed(sealing.NewRing(key), rand.Reader)
	at := wire.Key{Tenant: "t", Memory: "m", SubjectKind: "k", SubjectDigest: "d"}
	text, err := keyed.SealValue("Ada", []byte("ctx"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := keyed.OpenValue(text, []byte("ctx")); err != nil || got != "Ada" {
		t.Fatalf("open gave %v %v", got, err)
	}
	body, err := keyed.Seal(wire.Body{Fields: map[string]any{email: "Ada"}}, at, map[string]bool{email: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(sealedField(t, body), []byte("s1:abcdef")) {
		t.Fatal("the keyed sealer did not tag the ring key")
	}
	inputSealerNamesItsOwnID(t)
}

// inputSealerNamesItsOwnID says a sealer made with its own ids never names the memory key's id.
func inputSealerNamesItsOwnID(t *testing.T) {
	t.Helper()
	input, err := memory.NewRotatingAs("s1:input-live", "s1:input-previous",
		func() ([]byte, []byte, error) { return bytes.Repeat([]byte{6}, 32), bytes.Repeat([]byte{7}, 32), nil },
		rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	text, err := input.SealValue("run", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("s1:input-live")) || bytes.Contains(raw, []byte(memory.LiveKeyID)) {
		t.Fatal("the input sealer named the memory key id")
	}
}
