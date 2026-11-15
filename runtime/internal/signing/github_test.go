package signing_test

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

type gitHubVector struct {
	Value   string            `json:"signingValue"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
}

type gitHubFixtures struct {
	Documented gitHubVector   `json:"documented"`
	Deliveries []gitHubVector `json:"deliveries"`
}

func gitHubFixture(t *testing.T) gitHubFixtures {
	t.Helper()
	data, err := os.ReadFile("testdata/github.json")
	if err != nil {
		t.Fatal(err)
	}
	var f gitHubFixtures
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func (v gitHubVector) request() signing.Request {
	header := http.Header{}
	for name, value := range v.Headers {
		header.Set(name, value)
	}
	return signing.Request{
		Scheme: signing.SchemeGitHub, Secret: v.Value, Header: header, Body: []byte(v.Body),
		Now: time.Unix(1767225600, 0),
	}
}

func TestAC19GitHubsDocumentedVectorAndEveryRecordedDeliveryVerify(t *testing.T) {
	f := gitHubFixture(t)
	if err := signing.Verify(f.Documented.request()); err != nil {
		t.Fatalf("GitHub's documented vector: %v", err)
	}
	for _, delivery := range f.Deliveries {
		if err := signing.Verify(delivery.request()); err != nil {
			t.Errorf("the recorded %s delivery: %v", delivery.Headers["X-GitHub-Event"], err)
		}
	}
}

func TestAC19AGitHubDeliveryVerifiesAtAnyClockAsGitHubSignsNoTimestamp(t *testing.T) {
	r := gitHubFixture(t).Documented.request()
	r.Now = r.Now.Add(30 * 24 * time.Hour)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("a month later: %v", err)
	}
}

func TestAC19AChangedBodyAWrongSecretAMissingPrefixAWrongEncodingOrAMissingHeaderIsRefused(t *testing.T) {
	r := gitHubFixture(t).Deliveries[0].request()
	signature := r.Header.Get(signing.GitHubSignatureHeader)
	digest, _ := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	cases := map[string]func(signing.Request) signing.Request{
		"a changed body": func(c signing.Request) signing.Request {
			c.Body = append([]byte(nil), c.Body...)
			c.Body[len(c.Body)-2] = ' '
			return c
		},
		"a wrong secret": func(c signing.Request) signing.Request { c.Secret = "another-fake-secret"; return c },
		"a missing prefix": func(c signing.Request) signing.Request {
			return withSignature(c, strings.TrimPrefix(signature, "sha256="))
		},
		"a sha1 prefix": func(c signing.Request) signing.Request {
			return withSignature(c, "sha1="+strings.TrimPrefix(signature, "sha256="))
		},
		"base64 instead of hex": func(c signing.Request) signing.Request {
			return withSignature(c, "sha256="+base64.StdEncoding.EncodeToString(digest))
		},
		"an empty digest":  func(c signing.Request) signing.Request { return withSignature(c, "sha256=") },
		"a missing header": func(c signing.Request) signing.Request { return withSignature(c, "") },
		"no secret":        func(c signing.Request) signing.Request { c.Secret = ""; return c },
	}
	for name, change := range cases {
		refused(t, change(r), name)
	}
}

func TestAC19ADeliveryCarryingOnlyTheSHA1SignatureIsRefused(t *testing.T) {
	r := gitHubFixture(t).Deliveries[0].request()
	if r.Header.Get("X-Hub-Signature") == "" {
		t.Fatal("the recorded delivery carries its SHA-1 signature too")
	}
	r.Header.Del(signing.GitHubSignatureHeader)
	refused(t, r, "only X-Hub-Signature")
}

func withSignature(r signing.Request, value string) signing.Request {
	header := r.Header.Clone()
	header.Del(signing.GitHubSignatureHeader)
	if value != "" {
		header.Set(signing.GitHubSignatureHeader, value)
	}
	r.Header = header
	return r
}
