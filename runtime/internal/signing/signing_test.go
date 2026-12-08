package signing_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const (
	stripeFixture  = "stripe"
	slackFixture   = "slack"
	zendeskFixture = "zendesk"
)

type fixture struct {
	Scheme  string            `json:"scheme"`
	Value   string            `json:"signingValue"`
	Now     string            `json:"now"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
}

func load(t *testing.T, name string) fixture {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name+".json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) request(t *testing.T) signing.Request {
	t.Helper()
	seconds, err := strconv.ParseInt(f.Now, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	for name, value := range f.Headers {
		header.Set(name, value)
	}
	return signing.Request{
		Scheme: f.Scheme, Secret: f.Value, Header: header, Body: []byte(f.Body), Now: time.Unix(seconds, 0),
	}
}

func refused(t *testing.T, r signing.Request, why string) {
	t.Helper()
	if err := signing.Verify(r); !errors.Is(err, signing.ErrRefused) {
		t.Errorf("%s: got %v, want the one refusal", why, err)
	}
}

func TestAC2RecordedStripeSlackAndZendeskFixturesVerifyAtTheirPinnedClock(t *testing.T) {
	for _, name := range []string{stripeFixture, slackFixture, zendeskFixture} {
		if err := signing.Verify(load(t, name).request(t)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAC3ATamperedBodyAStaleTimestampOrTheWrongSecretIsRefused(t *testing.T) {
	for _, name := range []string{stripeFixture, slackFixture, zendeskFixture} {
		tampered := load(t, name).request(t)
		tampered.Body = append(tampered.Body, ' ')
		refused(t, tampered, name+" tampered body")
		stale := load(t, name).request(t)
		stale.Now = stale.Now.Add(signing.Tolerance + time.Second)
		refused(t, stale, name+" stale timestamp")
		wrong := load(t, name).request(t)
		wrong.Secret = "fake-other-secret"
		refused(t, wrong, name+" wrong secret")
		empty := load(t, name).request(t)
		empty.Secret = ""
		refused(t, empty, name+" no secret")
	}
}

func TestAC4AMissingOrMalformedSignatureHeaderOrAnUnknownSchemeIsRefused(t *testing.T) {
	headers := map[string]string{
		stripeFixture: "Stripe-Signature", slackFixture: "X-Slack-Signature", zendeskFixture: "X-Zendesk-Webhook-Signature",
	}
	for name, header := range headers {
		missing := load(t, name).request(t)
		missing.Header.Del(header)
		refused(t, missing, name+" missing header")
		malformed := load(t, name).request(t)
		malformed.Header.Set(header, "not a signature")
		refused(t, malformed, name+" malformed header")
	}
	unknown := load(t, stripeFixture).request(t)
	unknown.Scheme = "md5"
	refused(t, unknown, "unknown scheme")
	noStamp := load(t, slackFixture).request(t)
	noStamp.Header.Del("X-Slack-Request-Timestamp")
	refused(t, noStamp, "slack with no timestamp")
}

func TestAC5TheWindowAcceptsExactlyFiveMinutesAndRefusesOneSecondMoreEitherWay(t *testing.T) {
	for _, name := range []string{stripeFixture, slackFixture, zendeskFixture} {
		edge := load(t, name).request(t)
		edge.Now = edge.Now.Add(signing.Tolerance)
		if err := signing.Verify(edge); err != nil {
			t.Errorf("%s: exactly five minutes old was refused: %v", name, err)
		}
		old := load(t, name).request(t)
		old.Now = old.Now.Add(signing.Tolerance + time.Second)
		refused(t, old, name+" five minutes and one second old")
		future := load(t, name).request(t)
		future.Now = future.Now.Add(-signing.Tolerance - time.Second)
		refused(t, future, name+" five minutes and one second ahead")
	}
}

func TestFR5AStripeHeaderWithSeveralV1ValuesPassesWhenAnyMatches(t *testing.T) {
	r := load(t, stripeFixture).request(t)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("the fixture holds a wrong v1 first and the right one second: %v", err)
	}
	r.Header.Set("Stripe-Signature", "t=1767225600,v1=zz,v0=00")
	refused(t, r, "no matching v1")
}

func TestFR8TheHMACSchemeReadsNamedHeadersInHex(t *testing.T) {
	f := load(t, zendeskFixture)
	r := f.request(t)
	sum := r.Header.Get(signing.DefaultSignatureHeader)
	r.Header = http.Header{}
	r.Header.Set("X-Hook-Time", f.Headers[signing.DefaultTimestampHeader])
	r.Header.Set("X-Hook-Sig", sum)
	r.Headers = signing.Headers{Signature: "X-Hook-Sig", Timestamp: "X-Hook-Time", Encoding: signing.EncodingBase64}
	if err := signing.Verify(r); err != nil {
		t.Fatalf("named headers: %v", err)
	}
	r.Headers.Encoding = signing.EncodingHex
	refused(t, r, "base64 read as hex")
	r.Header.Set("X-Hook-Time", "")
	refused(t, r, "no timestamp")
}

func TestARefusalNeverNamesThePartThatFailedOrTheSecret(t *testing.T) {
	r := load(t, slackFixture).request(t)
	r.Secret = "fake-other-secret"
	err := signing.Verify(r)
	if !errors.Is(err, signing.ErrRefused) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error()+signing.Refused, r.Secret) ||
		strings.Contains(err.Error()+signing.Refused, r.Header.Get("X-Slack-Signature")) {
		t.Error("the refusal echoes a secret or a signature")
	}
}

func TestAC29AZendeskDeliveryWithNoTimestampOrAReserialisedBodyIsRefused(t *testing.T) {
	noStamp := load(t, zendeskFixture).request(t)
	noStamp.Header.Del(signing.DefaultTimestampHeader)
	refused(t, noStamp, "zendesk with no timestamp")
	again := load(t, zendeskFixture).request(t)
	var parsed any
	if err := json.Unmarshal(again.Body, &parsed); err != nil {
		t.Fatal(err)
	}
	body, err := json.MarshalIndent(parsed, "", " ")
	if err != nil || string(body) == string(again.Body) {
		t.Fatalf("the body did not change when it was written again: %v", err)
	}
	again.Body = body
	refused(t, again, "zendesk with its JSON body written again")
	if err := signing.Verify(load(t, zendeskFixture).request(t)); err != nil {
		t.Fatalf("the raw body as Zendesk signed it was refused: %v", err)
	}
}

// @obligation AC-6
// TestEveryVendorSchemeIsGatedThroughTheVendorList proves a delivery under a scheme the vendor list does not name for
// this package is refused whole, and that each scheme this package verifies is listed.
func TestEveryVendorSchemeIsGatedThroughTheVendorList(t *testing.T) {
	if err := signing.Verify(signing.Request{Scheme: "md5-of-the-body", Secret: "s"}); err == nil {
		t.Fatal("a scheme the vendor list does not name was verified")
	}
	listed := signing.VendorSchemes()
	for _, name := range []string{
		signing.SchemeStripe, signing.SchemeSlack, signing.SchemeHMAC, signing.SchemeHubSpot, signing.SchemeGitHub,
		signing.SchemeTeams, signing.SchemeEd25519, signing.SchemeTwilio,
	} {
		if !slices.Contains(listed, name) {
			t.Fatalf("the scheme %s is verified here but the vendor list does not name it for this package", name)
		}
	}
}
