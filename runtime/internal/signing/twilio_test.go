package signing_test

import (
	"crypto"
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

type twilioFixture struct {
	Value   string            `json:"signingValue"`
	URL     string            `json:"url"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
	JSON    struct {
		URL  string `json:"url"`
		Body string `json:"body"`
	} `json:"json"`
}

func twilio(t *testing.T) (signing.Request, twilioFixture) {
	t.Helper()
	data, err := os.ReadFile("testdata/twilio.json")
	if err != nil {
		t.Fatal(err)
	}
	var f twilioFixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	header := http.Header{}
	for name, value := range f.Headers {
		header.Set(name, value)
	}
	return signing.Request{
		Scheme: signing.SchemeTwilio, Secret: f.Value, Header: header, Body: []byte(f.Body), Method: "POST", URL: f.URL,
	}, f
}

func twilioSigned(r signing.Request, text string) signing.Request {
	mac := hmac.New(crypto.SHA1.New, []byte(r.Secret))
	mac.Write([]byte(text))
	r.Header = http.Header{}
	r.Header.Set(signing.TwilioSignatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return r
}

func TestAC20TwilioDocumentedExampleVerifiesWithItsAuthToken(t *testing.T) {
	r, _ := twilio(t)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("Twilio's documented example: %v", err)
	}
	form, _ := url.ParseQuery(string(r.Body))
	want := "https://example.com/myapp.php?foo=1&bar=2CallSidCA1234567890ABCDECaller+14158675310Digits1234" +
		"From+14158675310To+18005551212"
	if got := signing.TwilioSigned(r.URL, form); got != want {
		t.Fatalf("the signed text is %q", got)
	}
}

func TestAC20TwilioRefusesAChangedFieldAddressTokenOrSignature(t *testing.T) {
	r, _ := twilio(t)
	changes := map[string]func(signing.Request) signing.Request{
		"a changed field": func(r signing.Request) signing.Request {
			r.Body = []byte(strings.Replace(string(r.Body), "Digits=1234", "Digits=1235", 1))
			return r
		},
		"an added field": func(r signing.Request) signing.Request { r.Body = append(r.Body, "&Body=hi"...); return r },
		"another address": func(r signing.Request) signing.Request {
			r.URL = "https://example.com/myapp.php?foo=1&bar=3"
			return r
		},
		"another port": func(r signing.Request) signing.Request {
			r.URL = "https://example.com:8443/myapp.php?foo=1&bar=2"
			return r
		},
		"the wrong token":  func(r signing.Request) signing.Request { r.Secret = "54321"; return r },
		"no signature":     func(r signing.Request) signing.Request { r.Header = http.Header{}; return r },
		"no address":       func(r signing.Request) signing.Request { r.URL = ""; return r },
		"a broken address": func(r signing.Request) signing.Request { r.URL = "https://example.com/%zz"; return r },
		"a broken form":    func(r signing.Request) signing.Request { r.Body = []byte("a=%zz"); return r },
		"a signature not base64": func(r signing.Request) signing.Request {
			r.Header = http.Header{signing.TwilioSignatureHeader: {"not base64!"}}
			return r
		},
	}
	for why, change := range changes {
		refused(t, change(r), why)
	}
}

func TestAC20TwilioSortsRepeatedFieldsAndChecksAJSONBodyByItsHash(t *testing.T) {
	r, f := twilio(t)
	repeated := r
	repeated.Body = []byte("MediaUrl=b&MediaUrl=a&AccountSid=AC1")
	if err := signing.Verify(twilioSigned(repeated, r.URL+"AccountSidAC1MediaUrlaMediaUrlb")); err != nil {
		t.Fatalf("a repeated field sorted by value: %v", err)
	}
	asJSON := r
	asJSON.URL, asJSON.Body = f.JSON.URL, []byte(f.JSON.Body)
	if err := signing.Verify(twilioSigned(asJSON, f.JSON.URL)); err != nil {
		t.Fatalf("Twilio's documented JSON body and its bodySHA256: %v", err)
	}
	changed := twilioSigned(asJSON, f.JSON.URL)
	changed.Body = []byte(strings.Replace(f.JSON.Body, "CA1", "CA2", 1))
	refused(t, changed, "a JSON body that is not its hash")
	twice := twilioSigned(asJSON, f.JSON.URL+"&bodySHA256=0")
	twice.URL = f.JSON.URL + "&bodySHA256=0"
	refused(t, twice, "two body hashes")
}
