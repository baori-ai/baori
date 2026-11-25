package dsse

import "encoding/base64"

// BundleFromHeader decodes a signed bundle carried in an HTTP header value: base64url without padding (the C11
// Baori-Release-Bundle encoding). The value length is checked against limit before any decoding, so an oversized header
// costs nothing. An empty, oversized or malformed value is a malformed-envelope *Refusal. The bytes are not parsed
// or verified here; Verify and EnvelopeOfBundle do that.
func BundleFromHeader(value string, limit int) ([]byte, error) {
	if value == "" || len(value) > limit {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, Refuse(CodeMalformedEnvelope)
	}
	return raw, nil
}
