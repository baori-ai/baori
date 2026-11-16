package signing_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/signing"
)

const legacyHeader = "X-Hub-Signature"

func bodyOnlySHA1() signing.Headers {
	return signing.Headers{
		Signature: legacyHeader, Encoding: signing.EncodingHex, Algorithm: signing.AlgorithmSHA1, Prefix: "sha1=",
		Unstamped: true,
	}
}

func legacyOnly(t *testing.T) signing.Request {
	t.Helper()
	r := gitHubFixture(t).Deliveries[0].request()
	if r.Header.Get(legacyHeader) == "" {
		t.Fatal("the recorded delivery carries its SHA-1 signature")
	}
	r.Header = r.Header.Clone()
	r.Header.Del(signing.GitHubSignatureHeader)
	return r
}

func TestAC21ABodyOnlySHA1SignatureVerifiesOnlyWhereThePackageNamesSHA1(t *testing.T) {
	r := legacyOnly(t)
	r.Scheme, r.Headers = signing.SchemeHMAC, bodyOnlySHA1()
	if err := signing.Verify(r); err != nil {
		t.Fatalf("a sha1= hex HMAC-SHA1 of the raw body with no timestamp: %v", err)
	}
	r.Now = r.Now.Add(365 * 24 * time.Hour)
	if err := signing.Verify(r); err != nil {
		t.Fatalf("no timestamp is signed, so no clock refuses it: %v", err)
	}
	cases := map[string]func(signing.Request) signing.Request{
		"a changed body":     func(c signing.Request) signing.Request { c.Body = append(c.Body, ' '); return c },
		"a wrong secret":     func(c signing.Request) signing.Request { c.Secret += "x"; return c },
		"a wrong prefix":     func(c signing.Request) signing.Request { c.Headers.Prefix = "sha256="; return c },
		"the sha256 default": func(c signing.Request) signing.Request { c.Headers.Algorithm = ""; return c },
		"a timestamp needed": func(c signing.Request) signing.Request { c.Headers.Unstamped = false; return c },
	}
	for name, change := range cases {
		refused(t, change(r), name)
	}
	missing := r
	missing.Header = r.Header.Clone()
	missing.Header.Del(legacyHeader)
	refused(t, missing, "a missing signature")
}

func TestAC21ASHA256VendorNeverAcceptsSHA1(t *testing.T) {
	r := legacyOnly(t)
	refused(t, r, "the github scheme with only X-Hub-Signature")
	r.Scheme = signing.SchemeHMAC
	r.Headers = bodyOnlySHA1()
	r.Headers.Algorithm = ""
	refused(t, r, "hmac-sha256 with no algorithm named")
	mac := hmac.New(sha256.New, []byte(r.Secret))
	mac.Write(r.Body)
	r.Header.Set(legacyHeader, "sha1="+hex.EncodeToString(mac.Sum(nil)))
	if err := signing.Verify(r); err != nil {
		t.Fatalf("the same options with sha256 verify a SHA-256 signature: %v", err)
	}
}
