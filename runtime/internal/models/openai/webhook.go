package openai

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Tolerance is how far a webhook's timestamp may be from the guard's clock (the Standard Webhooks default).
const Tolerance = 5 * time.Minute

// ErrUnsigned refuses a webhook delivery whose signature is missing, wrong, or too old.
var ErrUnsigned = errors.New("the webhook delivery is not signed by the provider")

// Delivery is one verified webhook event: its id, the key a repeat shares, and the response it names.
type Delivery struct {
	ID       string
	Type     string
	Response string
}

// Verify checks a delivery's Standard Webhooks signature, an HMAC-SHA256 over id, timestamp and the raw body under
// the secret, and its timestamp, and only then reads the response id it names.
func Verify(secret string, header http.Header, body []byte, now time.Time) (Delivery, error) {
	id, stamp := header.Get("webhook-id"), header.Get("webhook-timestamp")
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if id == "" || err != nil || len(key) == 0 || !fresh(stamp, now) {
		return Delivery{}, ErrUnsigned
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + stamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	if !signed(header.Get("webhook-signature"), want) {
		return Delivery{}, ErrUnsigned
	}
	var event struct {
		Type string `json:"type"`
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &event) != nil || event.Data.ID == "" {
		return Delivery{}, ErrUnsigned
	}
	return Delivery{ID: id, Type: event.Type, Response: event.Data.ID}, nil
}

func fresh(stamp string, now time.Time) bool {
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return false
	}
	gap := now.Sub(time.Unix(seconds, 0))
	return gap <= Tolerance && gap >= -Tolerance
}

func signed(header string, want []byte) bool {
	for _, given := range strings.Fields(header) {
		version, value, found := strings.Cut(given, ",")
		got, err := base64.StdEncoding.DecodeString(value)
		if found && version == "v1" && err == nil && hmac.Equal(got, want) {
			return true
		}
	}
	return false
}
