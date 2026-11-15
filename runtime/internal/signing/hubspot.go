package signing

import (
	"crypto/hmac"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// The headers of HubSpot's v3 signature. The v1 and v2 headers are never read.
const (
	HubSpotSignatureHeader = "X-HubSpot-Signature-v3"
	HubSpotTimestampHeader = "X-HubSpot-Request-Timestamp"
)

// hubSpotEscapes are the only escapes HubSpot decodes in the address before it signs it.
var hubSpotEscapes = strings.NewReplacer(
	"%3A", ":", "%2F", "/", "%3F", "?", "%40", "@", "%21", "!", "%24", "$",
	"%27", "'", "%28", "(", "%29", ")", "%2A", "*", "%2C", ",", "%3B", ";",
)

// HubSpotAddress is the address as HubSpot signs it: the twelve escapes it lists decoded, every other one kept.
func HubSpotAddress(address string) string {
	return hubSpotEscapes.Replace(address)
}

// verifyHubSpot reads X-HubSpot-Signature-v3 as the base64 HMAC of method, address, raw body and the millisecond
// timestamp of X-HubSpot-Request-Timestamp, which must be within the window either way.
func verifyHubSpot(r Request) error {
	stamp := r.Header.Get(HubSpotTimestampHeader)
	millis, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || !within(time.UnixMilli(millis), r) {
		return ErrRefused
	}
	got, err := base64.StdEncoding.DecodeString(r.Header.Get(HubSpotSignatureHeader))
	if err != nil || len(got) == 0 {
		return ErrRefused
	}
	want := sign(r.Secret, []byte(r.Method), []byte(HubSpotAddress(r.URL)), r.Body, []byte(stamp))
	if !hmac.Equal(got, want) {
		return ErrRefused
	}
	return nil
}

func within(at time.Time, r Request) bool {
	window := r.Tolerance
	if window <= 0 {
		window = Tolerance
	}
	gap := r.Now.Sub(at)
	return gap <= window && gap >= -window
}
