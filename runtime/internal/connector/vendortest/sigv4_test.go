package vendortest_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

func checker() vendortest.SigV4 {
	return vendortest.SigV4{AccessKey: "AKIDFIXTURE", Secret: "fixture-planted", Region: "eu-west-1", Service: "s3"}
}

func signedSeen(t *testing.T, secret string, body string) vendortest.Seen {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPut,
		"https://bucket.s3.eu-west-1.amazonaws.com/a%20b.txt?x=1", bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "text/plain")
	if _, err := sigv4.SignHTTP(request, sigv4.Scope{
		AccessKey: checker().AccessKey, Secret: secret, Region: checker().Region, Service: checker().Service,
		Time: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}
	return vendortest.Seen{
		Method: request.Method, Host: request.URL.Host, Path: request.URL.Path, Query: request.URL.RawQuery,
		Header: request.Header, Body: []byte(body),
	}
}

func TestAC28TheFixtureAcceptsOnlyASignatureItRecomputesFromTheSecret(t *testing.T) {
	if err := checker().Verify(signedSeen(t, checker().Secret, "hello")); err != nil {
		t.Fatalf("a good signature was refused: %v", err)
	}
	broken := map[string]func(*vendortest.Seen){
		"wrong secret": func(s *vendortest.Seen) { *s = signedSeen(t, "other", "hello") },
		"no header":    func(s *vendortest.Seen) { s.Header.Del("Authorization") },
		"bad date":     func(s *vendortest.Seen) { s.Header.Set(sigv4.HeaderDate, "yesterday") },
		"body changed": func(s *vendortest.Seen) { s.Body = []byte("other") },
		"unsigned amz": func(s *vendortest.Seen) { s.Header.Set("X-Amz-Acl", "public-read") },
		"header gone":  func(s *vendortest.Seen) { s.Header.Del("Content-Type") },
		"bad query":    func(s *vendortest.Seen) { s.Query = "x=%zz" },
		"path changed": func(s *vendortest.Seen) { s.Path = "/other.txt" },
		"no host": func(s *vendortest.Seen) {
			s.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=AKIDFIXTURE/20261117/eu-west-1/s3/"+
				"aws4_request, SignedHeaders=content-type;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date, "+
				"Signature=00")
		},
	}
	for name, breaks := range broken {
		seen := signedSeen(t, checker().Secret, "hello")
		breaks(&seen)
		if err := checker().Verify(seen); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestAC28TheFixtureAnswersAFailedSignature403AndCarriesNothingOut(t *testing.T) {
	server := vendortest.New("bucket.s3.eu-west-1.amazonaws.com")
	defer server.Close()
	server.Verify(func(vendortest.Seen) error { return errors.New("refused") })
	client := &http.Client{Transport: server.Transport()}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"https://bucket.s3.eu-west-1.amazonaws.com/a.txt", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden || server.Executed() != 0 {
		t.Fatalf("a refused request answered %d and executed %d", response.StatusCode, server.Executed())
	}
}
