package signing_test

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // Twilio signs with HMAC-SHA1, as the vendor documents.
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	rotatedSigning = "whsec_previous-fixture"
	currentSigning = "whsec_current-fixture"
	otherPrevious  = "whsec_another-connections-previous"
	rotationBody   = `{"id":"evt_1","type":"invoice.paid"}`
	rotationURL    = "https://guard.example/webhooks/billing"
)

func rotationNow() time.Time { return time.Unix(1767225600, 0) }

func mac(fn func() hash.Hash, secret string, parts ...string) []byte {
	h := hmac.New(fn, []byte(secret))
	for _, part := range parts {
		h.Write([]byte(part))
	}
	return h.Sum(nil)
}

func hexOf(secret string, parts ...string) string {
	return hex.EncodeToString(mac(sha256.New, secret, parts...))
}

// signedBy is a delivery of each scheme signed with the secret given, as each sender signs it.
func signedBy(t *testing.T, scheme, secret string) signing.Request {
	t.Helper()
	stamp := strconv.FormatInt(rotationNow().Unix(), 10)
	header := http.Header{}
	r := signing.Request{
		Scheme: scheme, Header: header, Body: []byte(rotationBody), Now: rotationNow(),
		Method: http.MethodPost, URL: rotationURL,
	}
	switch scheme {
	case signing.SchemeStripe:
		header.Set("Stripe-Signature", "t="+stamp+",v1="+hexOf(secret, stamp, ".", rotationBody))
	case signing.SchemeSlack:
		header.Set("X-Slack-Request-Timestamp", stamp)
		header.Set("X-Slack-Signature", "v0="+hexOf(secret, "v0:"+stamp+":", rotationBody))
	case signing.SchemeHMAC:
		header.Set(signing.DefaultTimestampHeader, stamp)
		header.Set(signing.DefaultSignatureHeader,
			base64.StdEncoding.EncodeToString(mac(sha256.New, secret, stamp, rotationBody)))
	case signing.SchemeHubSpot:
		millis := strconv.FormatInt(rotationNow().UnixMilli(), 10)
		header.Set(signing.HubSpotTimestampHeader, millis)
		header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(
			mac(sha256.New, secret, http.MethodPost, rotationURL, rotationBody, millis)))
	case signing.SchemeGitHub:
		header.Set(signing.GitHubSignatureHeader, "sha256="+hexOf(secret, rotationBody))
	case signing.SchemeTwilio:
		r.Body = []byte("Body=hello&From=%2B15550001111")
		form, _ := url.ParseQuery(string(r.Body))
		header.Set(signing.TwilioSignatureHeader, base64.StdEncoding.EncodeToString(
			mac(sha1.New, secret, signing.TwilioSigned(rotationURL, form))))
	case signing.SchemeSecretHeader:
		r.Headers.Signature = telegramHeader
		header.Set(telegramHeader, secret)
	}
	return r
}

// TestAC41PreviousSigningSecretAcceptedDuringRotation is the failure test previous-signing-secret-accepted-during-
// rotation of TD-01M75WA9GXY3DEDHNY4TN1RQQT: a delivery signed with the replaced secret, refused before, now verifies
// while the previous secret is held, in every signing scheme, and one signed with any other secret does not.
func TestAC41PreviousSigningSecretAcceptedDuringRotation(t *testing.T) {
	schemes := []string{
		signing.SchemeStripe, signing.SchemeSlack, signing.SchemeHMAC, signing.SchemeHubSpot, signing.SchemeGitHub,
		signing.SchemeTwilio, signing.SchemeSecretHeader,
	}
	for _, scheme := range schemes {
		t.Run(scheme, func(t *testing.T) {
			current := signedBy(t, scheme, currentSigning)
			current.Secret, current.Previous = currentSigning, rotatedSigning
			if err := signing.Verify(current); err != nil {
				t.Fatalf("the current secret during a rotation: %v", err)
			}
			old := signedBy(t, scheme, rotatedSigning)
			old.Secret = currentSigning
			if err := signing.Verify(old); err == nil {
				t.Fatal("a delivery signed with the replaced secret verified with no previous secret held")
			}
			old.Previous = rotatedSigning
			if err := signing.Verify(old); err != nil {
				t.Fatalf("the previous secret during a rotation: %v", err)
			}
			other := signedBy(t, scheme, otherPrevious)
			other.Secret, other.Previous = currentSigning, rotatedSigning
			if err := signing.Verify(other); err == nil {
				t.Fatal("a delivery signed with another connection's previous secret verified")
			}
		})
	}
}

func TestAC41TheEd25519SchemeTakesTheReplacedPublicKeyDuringRotation(t *testing.T) {
	oldPublic, oldPrivate, _ := ed25519.GenerateKey(rand.Reader)
	newPublic, _, _ := ed25519.GenerateKey(rand.Reader)
	text := func(key ed25519.PublicKey) string {
		der, _ := x509.MarshalPKIXPublicKey(key)
		return base64.StdEncoding.EncodeToString(der)
	}
	header := http.Header{}
	header.Set(signing.Ed25519SignatureHeader,
		base64.StdEncoding.EncodeToString(ed25519.Sign(oldPrivate, []byte(rotationBody))))
	r := signing.Request{
		Scheme: signing.SchemeEd25519, Secret: text(newPublic), Header: header,
		Body: []byte(rotationBody), Now: rotationNow(),
	}
	if err := signing.Verify(r); err == nil {
		t.Fatal("a delivery signed under the replaced key verified with no previous key held")
	}
	r.Previous = text(oldPublic)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("the replaced key during a rotation: %v", err)
	}
}

func TestAC41TheTeamsSchemeHoldsNoPreviousAppID(t *testing.T) {
	r := signing.Request{
		Scheme: signing.SchemeTeams, Secret: currentSigning, Previous: rotatedSigning,
		Header: http.Header{}, Body: []byte(rotationBody), Now: rotationNow(),
	}
	if err := signing.Verify(r); err == nil {
		t.Fatal("a teams activity with no token verified")
	}
}
