package signing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// The header Twilio writes its signature in, and the query parameter of a JSON delivery's body hash.
const (
	TwilioSignatureHeader = "X-Twilio-Signature"
	TwilioBodyHash        = "bodySHA256"
)

// TwilioSigned is the text Twilio signs: the full address it called, then each form parameter's name and value with
// no delimiter, sorted by name in byte order and, for a name sent more than once, by value.
func TwilioSigned(address string, form url.Values) string {
	var text strings.Builder
	text.WriteString(address)
	for _, name := range slices.Sorted(maps.Keys(form)) {
		for _, value := range slices.Sorted(slices.Values(form[name])) {
			text.WriteString(name + value)
		}
	}
	return text.String()
}

// verifyTwilio reads X-Twilio-Signature as the base64 HMAC-SHA1, keyed with the auth token, of the public address and
// the form parameters. A JSON delivery names the hex SHA-256 of its raw body in its address's bodySHA256 parameter, so
// its body must match that hash and its address is signed alone. Twilio signs no timestamp, so a repeat is refused by
// its delivery id.
func verifyTwilio(r Request) error {
	got, err := base64.StdEncoding.DecodeString(r.Header.Get(TwilioSignatureHeader))
	if err != nil || len(got) == 0 || r.URL == "" {
		return ErrRefused
	}
	called, err := url.Parse(r.URL)
	if err != nil {
		return ErrRefused
	}
	form := url.Values{}
	if hash := called.Query()[TwilioBodyHash]; len(hash) > 0 {
		sum := sha256.Sum256(r.Body)
		if len(hash) != 1 || !hmac.Equal([]byte(strings.ToLower(hash[0])), []byte(hex.EncodeToString(sum[:]))) {
			return ErrRefused
		}
	} else if form, err = url.ParseQuery(string(r.Body)); err != nil {
		return ErrRefused
	}
	if !hmac.Equal(got, signWith(hashOf(AlgorithmSHA1), r.Secret, []byte(TwilioSigned(r.URL, form)))) {
		return ErrRefused
	}
	return nil
}
