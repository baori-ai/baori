package teams

import (
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

// KeysAddress is where Microsoft publishes the keys that sign the Bot Framework's tokens.
const KeysAddress = "https://login.botframework.com/v1/.well-known/keys"

// ErrNoKey marks a key id the published set does not hold.
var ErrNoKey = signing.ErrNoKey

// KeySet is Microsoft's published keys, the one key cache every issuer's tokens are checked against.
type KeySet = signing.KeySet

// NewKeySet returns a key set read from the address through the transport, KeysAddress when none is given.
func NewKeySet(transport http.RoundTripper, address string, now func() time.Time) *KeySet {
	if address == "" {
		address = KeysAddress
	}
	return signing.NewKeySet(transport, address, now)
}
