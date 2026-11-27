package main

import (
	"crypto/ecdsa"
	_ "embed"
	"errors"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// embeddedReleaseKey is Baori's own release public key, the one the runtime pin is signed with. Baori's release
// pipeline writes it beside runtime-pin.json; the customer gives no key.
//
//go:embed release-key.pub
var embeddedReleaseKey []byte

// PinKeyFileKey names a local release key file read instead of the embedded one, beside PinFileKey. It is for the
// tests only.
const PinKeyFileKey = "BAORI_DEPLOY_PIN_KEY_FILE"

const noReleaseKey = "Update Baori to a version that carries its release key, then run baori deploy again."

// releaseKey reads Baori's release public key: the embedded one, or the local file the test-only setting names.
func releaseKey(env func(string) string) (*ecdsa.PublicKey, error) {
	data := embeddedReleaseKey
	if path := overrideOf(env, PinKeyFileKey); path != "" {
		read, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			return nil, refuse(StepKey, CodeKeyUnreadable, noReleaseKey,
				errors.New("the local release key file could not be read"))
		}
		data = read
	}
	key, err := imagesig.ParseKey(data)
	if errors.Is(err, imagesig.ErrNoKey) {
		return nil, refuse(StepKey, CodeKeyUnset, noReleaseKey, errors.New("this build of deploy carries no release key"))
	}
	if err != nil {
		return nil, refuse(StepKey, CodeKeyUnreadable, noReleaseKey, err)
	}
	return key, nil
}
