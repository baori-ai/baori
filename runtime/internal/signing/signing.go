// Package signing verifies a signed webhook delivery: the signature over the exact raw body and the timestamp window,
// by the scheme a connection names. It reads only what it is given, holds no secret and logs nothing, so the guard's
// webhook door and a channel driver can call it alike. A refusal never says which part failed.
package signing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"hash"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The schemes a connection may name.
const (
	SchemeStripe  = "stripe"
	SchemeSlack   = "slack"
	SchemeHMAC    = "hmac-sha256"
	SchemeHubSpot = "hubspot-v3"
	SchemeGitHub  = "github"
	SchemeEd25519 = "ed25519"
	SchemeHint    = "hint"
	SchemeTwilio  = "twilio"
)

// Tolerance is how far a delivery's timestamp may be from now, either way, when a route states none.
const Tolerance = 5 * time.Minute

// Refused is the one sentence of every refused delivery. It names the next step and never which part failed.
const Refused = "This delivery could not be verified. Check that the sender signs it with this connection's " +
	"signing secret, then send it again."

// ErrRefused marks a delivery whose signature, timestamp or scheme did not verify.
var ErrRefused = errors.New("the delivery could not be verified")

// Request is what a delivery is verified from. Headers name the hmac-sha256 scheme's headers and encoding; an empty
// one takes the Zendesk default. Method and URL are the request line the hubspot-v3 and twilio schemes sign, the URL
// built from the guard's configured public address. Keys are Microsoft's published keys the teams scheme checks a token
// against, and the teams scheme's Secret is the bot's app id the token must be meant for. Previous is the secret a
// rotation replaced, taken while the caller holds it valid; the teams scheme, whose Secret is an app id, has none.
type Request struct {
	Scheme    string
	Method    string
	URL       string
	Secret    string
	Previous  string
	Header    http.Header
	Body      []byte
	Now       time.Time
	Tolerance time.Duration
	Headers   Headers
	Keys      TeamsKeys
}

// Headers are where the hmac-sha256 scheme reads its signature and timestamp, and how the signature is written.
type Headers struct {
	Signature    string
	Timestamp    string
	Encoding     string
	Algorithm    string
	Prefix       string
	Unstamped    bool
	SecretBase64 bool
}

// Verify checks a delivery under its scheme: the timestamp within the window and a signature that matches the HMAC of
// the timestamp and the raw body, compared in constant time. Any failure is ErrRefused. During a rotation a delivery
// signed with the previous secret verifies too, each secret checked the same constant-time way. Every scheme but the
// plain secret header must be one vendor-schemes.json lists for this package, else the delivery is refused.
func Verify(r Request) error {
	if r.Secret == "" {
		return ErrRefused
	}
	verify, known := verifiers()[r.Scheme]
	if !known || (r.Scheme != SchemeSecretHeader && !vendorListed(r.Scheme)) {
		return ErrRefused
	}
	if listed(r) {
		verify = verifyListed
	}
	err := verify(r)
	if err == nil || r.Previous == "" || r.Scheme == SchemeTeams {
		return err
	}
	r.Secret = r.Previous
	return verify(r)
}

// listed says whether a delivery is a Baori delivery, whose Baori-Signature may carry several signatures joined by
// commas during a rotation of the sender's secret. Base64 never holds a comma, so the list reads one way only.
func listed(r Request) bool {
	return r.Scheme == SchemeHMAC && r.Headers.orDefaults().Signature == DeliverySignatureHeader
}

// MaxDeliverySignatures is how many signatures a Baori-Signature list may carry: a sender signs with its current
// secret and, during a rotation, its previous one, and never more.
const MaxDeliverySignatures = 2

// verifyListed checks each signature of a Baori-Signature list the hmac-sha256 way, so a receiver holding either the
// current or the previous secret of the sender verifies. A list of more than MaxDeliverySignatures is refused before
// any hashing, so a caller cannot make one request cost many full-body HMACs. It refuses when none matches.
func verifyListed(r Request) error {
	parts := strings.SplitN(r.Header.Get(DeliverySignatureHeader), ",", MaxDeliverySignatures+1)
	if len(parts) > MaxDeliverySignatures {
		return ErrRefused
	}
	for _, part := range parts {
		if checkHMAC(r, part) == nil {
			return nil
		}
	}
	return ErrRefused
}

// verifiers is the check of each scheme by its name.
func verifiers() map[string]func(Request) error {
	return map[string]func(Request) error{
		SchemeStripe:       verifyStripe,
		SchemeSlack:        verifySlack,
		SchemeHMAC:         verifyHMAC,
		SchemeHubSpot:      verifyHubSpot,
		SchemeGitHub:       verifyGitHub,
		SchemeTeams:        verifyTeams,
		SchemeEd25519:      verifyEd25519,
		SchemeTwilio:       verifyTwilio,
		SchemeSecretHeader: verifySecretHeader,
	}
}

// The headers a Baori delivery carries: its stable id, the same on every attempt so a receiver dedupes on it, its
// unix-seconds timestamp and its hmac-sha256 signature, base64.
const (
	DeliveryIDHeader        = "Baori-Delivery"
	DeliveryTimestampHeader = "Baori-Timestamp"
	DeliverySignatureHeader = "Baori-Signature"
)

// DeliveryHeaders are where a Baori delivery carries its signature and timestamp, the signature base64 as the
// scheme's default. A receiver verifies with Request{Scheme: SchemeHMAC, Headers: DeliveryHeaders()}.
func DeliveryHeaders() Headers {
	return Headers{Signature: DeliverySignatureHeader, Timestamp: DeliveryTimestampHeader}
}

// Stamp is a time as the hmac-sha256 scheme's timestamp header carries it: unix seconds.
func Stamp(at time.Time) string {
	return strconv.FormatInt(at.Unix(), 10)
}

// Sign is the hmac-sha256 signature of a timestamp and a raw body under secret, base64, exactly what Verify checks
// for the hmac-sha256 scheme with its default encoding. A sender signs every attempt afresh with a fresh timestamp.
func Sign(secret, timestamp string, body []byte) string {
	return base64.StdEncoding.EncodeToString(sign(secret, []byte(timestamp), body))
}

// SignBoth is the Baori-Signature of an attempt sent during a rotation: the signature under the current secret and the
// one under the previous secret, joined by a comma, so a receiver holding either verifies. Neither secret is kept.
func SignBoth(current, previous, timestamp string, body []byte) string {
	return Sign(current, timestamp, body) + "," + Sign(previous, timestamp, body)
}

func sign(secret string, parts ...[]byte) []byte {
	return signWith(sha256.New, secret, parts...)
}

func signWith(hash func() hash.Hash, secret string, parts ...[]byte) []byte {
	mac := hmac.New(hash, []byte(secret))
	for _, part := range parts {
		mac.Write(part)
	}
	return mac.Sum(nil)
}

// fresh says whether a timestamp, unix seconds or RFC 3339, is within the window around now, both edges included.
func fresh(stamp string, r Request) bool {
	at, ok := parseStamp(stamp)
	return ok && within(at, r)
}

func parseStamp(stamp string) (time.Time, bool) {
	stamp = strings.TrimSpace(stamp)
	if stamp == "" {
		return time.Time{}, false
	}
	if seconds, err := strconv.ParseInt(stamp, 10, 64); err == nil {
		return time.Unix(seconds, 0), true
	}
	at, err := time.Parse(time.RFC3339, stamp)
	return at, err == nil
}
