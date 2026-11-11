package signing

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// The Zendesk defaults of the hmac-sha256 scheme.
const (
	DefaultSignatureHeader = "X-Zendesk-Webhook-Signature"
	DefaultTimestampHeader = "X-Zendesk-Webhook-Signature-Timestamp"
	EncodingBase64         = "base64"
	EncodingHex            = "hex"
)

// verifyStripe reads Stripe-Signature as t=<unix>,v1=<hex>[,v1=<hex>...] and passes when any v1 is the HMAC of
// <t>.<raw body>.
func verifyStripe(r Request) error {
	var stamp string
	var candidates []string
	for part := range strings.SplitSeq(r.Header.Get("Stripe-Signature"), ",") {
		name, value, found := strings.Cut(strings.TrimSpace(part), "=")
		switch {
		case !found:
			continue
		case name == "t":
			stamp = value
		case name == "v1":
			candidates = append(candidates, value)
		}
	}
	if !fresh(stamp, r) {
		return ErrRefused
	}
	want := sign(r.Secret, []byte(stamp), []byte("."), r.Body)
	for _, candidate := range candidates {
		if got, err := hex.DecodeString(candidate); err == nil && hmac.Equal(got, want) {
			return nil
		}
	}
	return ErrRefused
}

// verifySlack checks X-Slack-Signature, v0=<hex>, against the HMAC of v0:<X-Slack-Request-Timestamp>:<raw body>.
func verifySlack(r Request) error {
	stamp := r.Header.Get("X-Slack-Request-Timestamp")
	if !fresh(stamp, r) {
		return ErrRefused
	}
	signature, found := strings.CutPrefix(r.Header.Get("X-Slack-Signature"), "v0=")
	got, err := hex.DecodeString(signature)
	if !found || err != nil {
		return ErrRefused
	}
	if !hmac.Equal(got, sign(r.Secret, []byte("v0:"+stamp+":"), r.Body)) {
		return ErrRefused
	}
	return nil
}

// verifyHMAC checks the named signature header against the HMAC of <timestamp><raw body>, in hex or base64.
func verifyHMAC(r Request) error {
	headers := r.Headers.orDefaults()
	stamp := r.Header.Get(headers.Timestamp)
	if !fresh(stamp, r) {
		return ErrRefused
	}
	got, ok := decode(headers.Encoding, strings.TrimSpace(r.Header.Get(headers.Signature)))
	if !ok || !hmac.Equal(got, sign(r.Secret, []byte(stamp), r.Body)) {
		return ErrRefused
	}
	return nil
}

func (h Headers) orDefaults() Headers {
	if h.Signature == "" {
		h.Signature = DefaultSignatureHeader
	}
	if h.Timestamp == "" {
		h.Timestamp = DefaultTimestampHeader
	}
	if h.Encoding == "" {
		h.Encoding = EncodingBase64
	}
	return h
}

func decode(encoding, text string) ([]byte, bool) {
	if text == "" {
		return nil, false
	}
	var decoded []byte
	var err error
	if encoding == EncodingHex {
		decoded, err = hex.DecodeString(text)
	} else {
		decoded, err = base64.StdEncoding.DecodeString(text)
	}
	return decoded, err == nil
}
