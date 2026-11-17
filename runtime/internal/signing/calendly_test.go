package signing_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	calendlyHeader = "Calendly-Webhook-Signature"
	calendlyKey    = "fixture_calendly-signing-key-planted-17"
	calendlyBody   = `{"created_at":"2026-11-17T09:00:00.000000Z","event":"invitee.created","payload":{}}`
)

func calendlySignature(key string, at int64, body string) string {
	stamp := strconv.FormatInt(at, 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(stamp + "." + body))
	return "t=" + stamp + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func calendlyDelivery(header, value string, now time.Time) signing.Request {
	sent := http.Header{}
	if value != "" {
		sent.Set(header, value)
	}
	return signing.Request{
		Scheme: signing.SchemeStripe, Secret: calendlyKey, Header: sent, Body: []byte(calendlyBody), Now: now,
		Headers: signing.Headers{Signature: calendlyHeader},
	}
}

func TestAC20TheStripeSchemeReadsCalendlysHeaderWhenAPackageNamesIt(t *testing.T) {
	now := time.Unix(1763370000, 0)
	good := calendlySignature(calendlyKey, now.Unix(), calendlyBody)
	if err := signing.Verify(calendlyDelivery(calendlyHeader, good, now)); err != nil {
		t.Fatalf("a valid Calendly signature was refused: %v", err)
	}
	for why, r := range map[string]signing.Request{
		"a wrong key":         calendlyDelivery(calendlyHeader, calendlySignature("fake-other", now.Unix(), calendlyBody), now),
		"no signature":        calendlyDelivery(calendlyHeader, "", now),
		"a stale signature":   calendlyDelivery(calendlyHeader, good, now.Add(signing.Tolerance+time.Second)),
		"an altered body":     calendlyDelivery(calendlyHeader, calendlySignature(calendlyKey, now.Unix(), "{}"), now),
		"the Stripe header":   calendlyDelivery(signing.StripeSignatureHeader, good, now),
		"a malformed v1 only": calendlyDelivery(calendlyHeader, "v1=zz", now),
	} {
		refused(t, r, why)
	}
	unnamed := calendlyDelivery(signing.StripeSignatureHeader, good, now)
	unnamed.Headers = signing.Headers{}
	if err := signing.Verify(unnamed); err != nil {
		t.Fatalf("a route naming no header must still read Stripe-Signature: %v", err)
	}
}
