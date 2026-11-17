package sigv4_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

func TestAC28ASignedRequestCarriesItsHashChecksumDateAndCanonicalQuery(t *testing.T) {
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPut,
		"https://example.amazonaws.com/a?b=c+d&a=1", bytes.NewReader([]byte("Welcome to Amazon S3.")))
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "bucket.example.amazonaws.com"
	request.Header.Set("Content-Type", "text/plain")
	signature, err := sigv4.SignHTTP(request, s3Scope())
	if err != nil || len(signature) != 64 {
		t.Fatalf("signature %q %v", signature, err)
	}
	if request.URL.RawQuery != "a=1&b=c%20d" ||
		request.Header.Get(sigv4.HeaderContentSHA256) != sigv4.Hash([]byte("Welcome to Amazon S3.")) ||
		request.Header.Get(sigv4.HeaderChecksumSHA256) == "" || request.Header.Get(sigv4.HeaderDate) != s3Date ||
		!strings.Contains(request.Header.Get("Authorization"),
			"SignedHeaders=content-type;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date") {
		t.Fatalf("signed %v %s", request.Header, request.URL.RawQuery)
	}
}

func TestAC28ARequestWithNoBodyHashesTheEmptyBodyAndSendsNoChecksum(t *testing.T) {
	request := &http.Request{
		Method: http.MethodGet, Header: http.Header{}, URL: mustURL(t, "https://example.amazonaws.com/"),
	}
	if _, err := sigv4.SignHTTP(request, s3Scope()); err != nil {
		t.Fatal(err)
	}
	if request.Header.Get(sigv4.HeaderContentSHA256) != emptyHash || request.Header.Get(sigv4.HeaderChecksumSHA256) != "" {
		t.Fatalf("signed %v", request.Header)
	}
}

func TestAC28ABodyThatCannotBeReadAgainIsNotSigned(t *testing.T) {
	request := &http.Request{
		Method: http.MethodPut, Header: http.Header{}, URL: mustURL(t, "https://example.amazonaws.com/"),
		GetBody: func() (io.ReadCloser, error) { return nil, errors.New("gone") },
	}
	if _, err := sigv4.SignHTTP(request, s3Scope()); err == nil || request.Header.Get("Authorization") != "" {
		t.Fatalf("an unreadable body was signed: %v", err)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
