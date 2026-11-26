package framewire

import (
	"crypto/ecdsa"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

func signerKeyOf(t *testing.T, key *ecdsa.PrivateKey) string {
	t.Helper()
	encoded, err := egret.MarshalKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
