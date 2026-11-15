package signing_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

type hubSpotFixture struct {
	Value   string            `json:"signingValue"`
	Now     string            `json:"now"`
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
}

func hubSpot(t *testing.T) signing.Request {
	t.Helper()
	data, err := os.ReadFile("testdata/hubspot.json")
	if err != nil {
		t.Fatal(err)
	}
	var f hubSpotFixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	seconds, err := strconv.ParseInt(f.Now, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	for name, value := range f.Headers {
		header.Set(name, value)
	}
	return signing.Request{
		Scheme: signing.SchemeHubSpot, Secret: f.Value, Header: header, Body: []byte(f.Body),
		Now: time.Unix(seconds, 0), Method: f.Method, URL: f.URL,
	}
}

func signedAt(r signing.Request, at time.Time) signing.Request {
	stamp := strconv.FormatInt(at.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(r.Secret))
	mac.Write([]byte(r.Method + signing.HubSpotAddress(r.URL) + string(r.Body) + stamp))
	header := http.Header{}
	header.Set(signing.HubSpotTimestampHeader, stamp)
	header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	r.Header = header
	return r
}

func TestAC20AVectorFromHubSpotsDocumentedSignedStringVerifies(t *testing.T) {
	if err := signing.Verify(hubSpot(t)); err != nil {
		t.Fatalf("the recorded HubSpot delivery: %v", err)
	}
}

func TestAC20TheWindowRefusesAStaleFutureOrSecondsTimestamp(t *testing.T) {
	r := hubSpot(t)
	if err := signing.Verify(signedAt(r, r.Now.Add(-signing.Tolerance))); err != nil {
		t.Errorf("a timestamp exactly 5 minutes old: %v", err)
	}
	refused(t, signedAt(r, r.Now.Add(-signing.Tolerance-time.Millisecond)), "one millisecond past 5 minutes")
	refused(t, signedAt(r, r.Now.Add(signing.Tolerance+time.Millisecond)), "in the future")
	seconds := signedAt(r, r.Now)
	stamp := strconv.FormatInt(r.Now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(r.Secret))
	mac.Write([]byte(r.Method + signing.HubSpotAddress(r.URL) + string(r.Body) + stamp))
	seconds.Header.Set(signing.HubSpotTimestampHeader, stamp)
	seconds.Header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	refused(t, seconds, "a seconds timestamp")
	short := r
	short.Tolerance = time.Minute
	refused(t, signedAt(short, r.Now.Add(-2*time.Minute)), "a route's own window")
}

func TestAC20AChangedMethodAddressBodyOrSignatureByteIsRefused(t *testing.T) {
	method := hubSpot(t)
	method.Method = http.MethodPut
	refused(t, method, "a changed method")
	address := hubSpot(t)
	address.URL += "&more=1"
	refused(t, address, "a changed address")
	body := hubSpot(t)
	body.Body = append(body.Body, ' ')
	refused(t, body, "a changed body")
	signature := hubSpot(t)
	raw, _ := base64.StdEncoding.DecodeString(signature.Header.Get(signing.HubSpotSignatureHeader))
	raw[0] ^= 1
	signature.Header.Set(signing.HubSpotSignatureHeader, base64.StdEncoding.EncodeToString(raw))
	refused(t, signature, "a changed signature byte")
	garbled := hubSpot(t)
	garbled.Header.Set(signing.HubSpotSignatureHeader, "not base64!")
	refused(t, garbled, "a signature that is not base64")
}

func TestAC20AMissingHeaderAnEmptySecretOrTheV1AndV2HeadersAreRefused(t *testing.T) {
	for _, name := range []string{signing.HubSpotSignatureHeader, signing.HubSpotTimestampHeader} {
		missing := hubSpot(t)
		missing.Header.Del(name)
		refused(t, missing, "no "+name)
	}
	empty := hubSpot(t)
	empty.Secret = ""
	refused(t, empty, "an empty secret")
	older := hubSpot(t)
	signature := older.Header.Get(signing.HubSpotSignatureHeader)
	older.Header.Del(signing.HubSpotSignatureHeader)
	older.Header.Set("X-HubSpot-Signature", signature)
	older.Header.Set("X-HubSpot-Signature-Version", "v2")
	refused(t, older, "the v1 and v2 headers")
}

func TestAC20EachOfTheTwelveListedEscapesIsDecodedAndNoOther(t *testing.T) {
	escapes := map[string]string{
		"%3A": ":", "%2F": "/", "%3F": "?", "%40": "@", "%21": "!", "%24": "$",
		"%27": "'", "%28": "(", "%29": ")", "%2A": "*", "%2C": ",", "%3B": ";",
	}
	for escape, plain := range escapes {
		const at = "https://guard.example.com/a?q="
		if got := signing.HubSpotAddress(at + escape); got != at+plain {
			t.Errorf("%s decoded to %s", escape, got)
		}
	}
	kept := "https://guard.example.com/a?q=%20%2B%3a"
	if got := signing.HubSpotAddress(kept); got != kept {
		t.Errorf("an unlisted escape was decoded: %s", got)
	}
	r := hubSpot(t)
	r.URL = kept
	if err := signing.Verify(signedAt(r, r.Now)); err != nil {
		t.Errorf("an address with unlisted escapes kept: %v", err)
	}
}
