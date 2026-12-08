package phasehwire

import (
	"context"
	"encoding/hex"
	"errors"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

// pictureKeyInfo starts the HKDF info of a tenant's picture key, and the seal context the picture's keyring opens
// it under: both name the tenant after it.
const pictureKeyInfo = "baori brain picture tenant key v1\x00"

// pictureKeySize is the byte length of a tenant's picture key, a SHA-256 output as before.
const pictureKeySize = 32

// errNoMemoryKey refuses a picture key when the guard holds no memory key to derive it from.
var errNoMemoryKey = errors.New("the picture's key derives from the memory key, which is not set")

// DerivedVault is the picture's vault of tenant keys with nothing stored (D-01M80AMRHGPME1JMK2B19YFMCF): each tenant's
// key is derived with HKDF-SHA256 from the memory digest key, the tenant id in the info, and handed to the keyring
// sealed as it asks, so the key never sits beside the digests and no new secret store exists. The derivation is the kdf
// job, byte-identical to the HKDF-SHA256 it always was.
type DerivedVault struct {
	Root   []byte
	Sealer *memory.Sealer
}

// Sealed gives the tenant's derived key, sealed for the keyring.
func (v DerivedVault) Sealed(_ context.Context, tenant string) (string, bool, error) {
	if len(v.Root) == 0 || v.Sealer == nil {
		return "", false, errNoMemoryKey
	}
	key, err := cryptojob.DeriveKey(cryptojob.RawSecret(v.Root), nil, pictureKeyInfo+tenant, pictureKeySize)
	if err != nil {
		return "", false, err
	}
	sealed, err := v.Sealer.SealValue(hex.EncodeToString(key), []byte(pictureKeyInfo+tenant))
	return sealed, err == nil, err
}

// Keep keeps nothing: the key is derived again on every start.
func (DerivedVault) Keep(context.Context, string, string) error {
	return nil
}
