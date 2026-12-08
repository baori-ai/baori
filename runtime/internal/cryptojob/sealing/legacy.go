package sealing

import (
	"bytes"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
)

// formatV1 is how every tagged value starts: magic 0xB5 0x53, then format version 0x01 (sealed-format.md).
var formatV1 = []byte{0xB5, 0x53, 0x01} //nolint:gochecknoglobals // a constant byte prefix

// Values sealed before the tagged format are the 12-byte nonce, then the AES-256-GCM ciphertext and tag, with the
// caller's context alone as additional data. The crypto suite lists them as stillAccepted sealing /
// aes-256-gcm-untagged until its end date (2027-06-30). Until then the sealing job tries such a value against the
// ring's legacy keys, in order, and reports it as stale, so the site seals it again, tagged, on its next write. After
// the end date it is refused.

// Legacy gives the keys an untagged value is tried against, in order.
func (r *Ring) Legacy() []cryptojob.SecretKey {
	if r == nil {
		return nil
	}
	return append([]cryptojob.SecretKey(nil), r.legacy...)
}

// WithLegacy sets the keys an untagged value is tried against, in order, replacing the ring's own keys. A site whose
// old values were sealed under a key it no longer seals with (the held store's old derivation) names it here; no
// keys means untagged values are never opened.
func (r *Ring) WithLegacy(keys ...cryptojob.SecretKey) *Ring {
	r.legacy = nil
	for _, k := range keys {
		if k != nil {
			r.legacy = append(r.legacy, k)
		}
	}
	return r
}

// Tagged reports whether a value starts with the format version 1 tag. A value that does not is a legacy value.
func Tagged(sealed []byte) bool { return bytes.HasPrefix(sealed, formatV1) }
