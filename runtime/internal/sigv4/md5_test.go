package sigv4_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The Content-MD5 of the body below, as s3.Client.put sends it.
const (
	md5Body  = `<Tagging><TagSet><Tag><Key>baori:managed</Key><Value>true</Value></Tag></TagSet></Tagging>`
	md5Value = "he5EFzHbXKX+Qk1dlJDfyg=="
	md5Type  = "Content-Type"
	md5XML   = "application/xml"
)

func signedPut(t *testing.T, header map[string]string) (*http.Request, vendortest.Seen) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPut,
		"https://s3.eu-west-3.amazonaws.com/bucket?tagging=", bytes.NewReader([]byte(md5Body)))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range header {
		request.Header.Set(name, value)
	}
	if _, err := sigv4.SignHTTP(request, s3Scope()); err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(request.Body)
	return request, vendortest.Seen{
		Method: request.Method, Host: request.URL.Host, Path: request.URL.Path, Query: request.URL.RawQuery,
		Header: request.Header, Body: body,
	}
}

func signedNames(t *testing.T, request *http.Request) []string {
	t.Helper()
	parsed, err := sigv4.Parse(request.Header.Get("Authorization"))
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Headers
}

// TestAC3ContentMD5IsSignedWhenItIsSentAndOnlyThen covers the S3 refusal HeadersNotSigned content-md5: a request
// that carries Content-MD5 names it in SignedHeaders and verifies as S3 recomputes it; one without it does not name
// it; and a header the transport may rewrite is never signed.
func TestAC3ContentMD5IsSignedWhenItIsSentAndOnlyThen(t *testing.T) {
	scope := s3Scope()
	check := vendortest.SigV4{AccessKey: scope.AccessKey, Secret: scope.Secret, Region: scope.Region, Service: "s3"}
	for _, tc := range []struct {
		name   string
		header map[string]string
		want   string
	}{
		{
			"with Content-MD5",
			map[string]string{"Content-MD5": md5Value, md5Type: md5XML},
			"content-md5;content-type;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date",
		},
		{
			"without Content-MD5",
			map[string]string{md5Type: md5XML},
			"content-type;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date",
		},
		{
			"with headers the transport may rewrite",
			map[string]string{"Content-MD5": md5Value, "User-Agent": "baori", "Accept-Encoding": "gzip"},
			"content-md5;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request, seen := signedPut(t, tc.header)
			if got := strings.Join(signedNames(t, request), ";"); got != tc.want {
				t.Fatalf("SignedHeaders: got %s, want %s", got, tc.want)
			}
			if err := check.Verify(seen); err != nil {
				t.Fatalf("the request does not verify as S3 recomputes it: %v", err)
			}
		})
	}
}

// TestAC3AnUnsignedContentMD5IsRefusedAsS3Does keeps the fixture honest: a Content-MD5 added after signing is
// refused, as real S3 answered HeadersNotSigned content-md5.
func TestAC3AnUnsignedContentMD5IsRefusedAsS3Does(t *testing.T) {
	scope := s3Scope()
	check := vendortest.SigV4{AccessKey: scope.AccessKey, Secret: scope.Secret, Region: scope.Region, Service: "s3"}
	_, seen := signedPut(t, nil)
	seen.Header.Set("Content-MD5", md5Value)
	if err := check.Verify(seen); err == nil {
		t.Fatal("got a request with an unsigned Content-MD5 accepted, want it refused")
	}
}
