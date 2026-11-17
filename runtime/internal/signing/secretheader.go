package signing

import (
	"crypto/hmac"
	"crypto/sha256"
)

// SchemeSecretHeader names a sender that signs nothing and sends back, in one header, a shared secret it was given,
// as Telegram sends the secret_token of setWebhook in X-Telegram-Bot-Api-Secret-Token.
const SchemeSecretHeader = "secret-header"

// verifySecretHeader compares the header the route names with the secret in constant time, over the hash of each so
// the time taken says nothing of either length. A route that names no header, or a delivery without it, is refused.
// The sender signs no body and no timestamp, so a repeat is refused by its delivery id.
func verifySecretHeader(r Request) error {
	if r.Headers.Signature == "" {
		return ErrRefused
	}
	sent := r.Header.Values(r.Headers.Signature)
	if len(sent) != 1 || sent[0] == "" {
		return ErrRefused
	}
	got, want := sha256.Sum256([]byte(sent[0])), sha256.Sum256([]byte(r.Secret))
	if !hmac.Equal(got[:], want[:]) {
		return ErrRefused
	}
	return nil
}
