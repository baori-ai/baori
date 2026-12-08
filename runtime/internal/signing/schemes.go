package signing

import (
	"crypto"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"slices"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// signingFiles is where the vendor list names the files of this package, so the schemes it allows are the entries
// whose files sit here.
const signingFiles = "runtime/internal/signing/"

// vendorSchemes reads, once, the names of the schemes vendor-schemes.json allows this package to verify. An unreadable
// list allows none, so every delivery is refused rather than checked under a scheme nobody listed.
var vendorSchemes = sync.OnceValue(func() []string { //nolint:gochecknoglobals // the embedded list, read once
	listed, err := suite.Vendor()
	if err != nil {
		return nil
	}
	var names []string
	for _, scheme := range listed {
		if slices.ContainsFunc(scheme.Files, func(f string) bool { return strings.HasPrefix(f, signingFiles) }) {
			names = append(names, scheme.Name)
		}
	}
	return names
})

// VendorSchemes is the names of the vendor schemes this package may verify, in the order vendor-schemes.json lists
// them. The vendor chose each algorithm, not Baori, so these stay outside the crypto suite.
func VendorSchemes() []string { return slices.Clone(vendorSchemes()) }

// vendorListed says whether vendor-schemes.json allows the scheme.
func vendorListed(name string) bool { return slices.Contains(vendorSchemes(), name) }

// The Zendesk defaults of the hmac-sha256 scheme.
const (
	DefaultSignatureHeader = "X-Zendesk-Webhook-Signature"
	DefaultTimestampHeader = "X-Zendesk-Webhook-Signature-Timestamp"
	EncodingBase64         = "base64"
	EncodingHex            = "hex"
	AlgorithmSHA1          = "sha1"
)

// StripeSignatureHeader is where the stripe scheme reads its signature when a package names no other header.
const StripeSignatureHeader = "Stripe-Signature"

// verifyStripe reads Stripe-Signature, or the header a package names, such as Calendly-Webhook-Signature, as
// t=<unix>,v1=<hex>[,v1=<hex>...] and passes when any v1 is the HMAC of <t>.<raw body>.
func verifyStripe(r Request) error {
	header := r.Headers.Signature
	if header == "" {
		header = StripeSignatureHeader
	}
	stamp, candidates := stripeParts(r.Header.Get(header))
	if !vendorListed(SchemeStripe) || !fresh(stamp, r) {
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

// stripeParts reads a Stripe-Signature value, t=<unix>,v1=<hex>[,v1=<hex>...], as its timestamp and its v1 values.
func stripeParts(value string) (string, []string) {
	var stamp string
	var candidates []string
	for part := range strings.SplitSeq(value, ",") {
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
	return stamp, candidates
}

// verifySlack checks X-Slack-Signature, v0=<hex>, against the HMAC of v0:<X-Slack-Request-Timestamp>:<raw body>.
func verifySlack(r Request) error {
	stamp := r.Header.Get("X-Slack-Request-Timestamp")
	if !vendorListed(SchemeSlack) || !fresh(stamp, r) {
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

// verifyHMAC checks the named signature header, after its prefix, against the HMAC of <timestamp><raw body>, in hex
// or base64. An unstamped delivery signs the raw body alone, and AlgorithmSHA1 is taken only when a package names it.
func verifyHMAC(r Request) error {
	return checkHMAC(r, r.Header.Get(r.Headers.orDefaults().Signature))
}

// checkHMAC checks one signature, as sent, against the hmac-sha256 of the timestamp and the raw body.
func checkHMAC(r Request, signature string) error {
	if !vendorListed(SchemeHMAC) {
		return ErrRefused
	}
	headers := r.Headers.orDefaults()
	stamp := ""
	if !headers.Unstamped {
		stamp = r.Header.Get(headers.Timestamp)
		if !fresh(stamp, r) {
			return ErrRefused
		}
	}
	key, keyed := keyOf(headers, r.Secret)
	text, found := strings.CutPrefix(strings.TrimSpace(signature), headers.Prefix)
	got, ok := decode(headers.Encoding, text)
	if !keyed || !found || !ok || !hmac.Equal(got, signWith(hashOf(headers.Algorithm), key, []byte(stamp), r.Body)) {
		return ErrRefused
	}
	return nil
}

// keyOf is the HMAC key: the secret as it is, or the bytes of a base64 secret when the package says so.
func keyOf(headers Headers, secret string) (string, bool) {
	if !headers.SecretBase64 {
		return secret, true
	}
	decoded, ok := decode(EncodingBase64, secret)
	return string(decoded), ok
}

func hashOf(algorithm string) func() hash.Hash {
	if algorithm == AlgorithmSHA1 {
		return crypto.SHA1.New
	}
	return sha256.New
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
