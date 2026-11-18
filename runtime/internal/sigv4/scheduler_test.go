package sigv4_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

const scheduleBody = `{"GroupName":"baori-wakes","ScheduleExpression":"at(2026-11-18T09:00:00)"}`

func signed(t *testing.T, scope sigv4.Scope, url string) (*http.Request, vendortest.Seen) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url,
		bytes.NewReader([]byte(scheduleBody)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if _, err := sigv4.SignHTTP(request, scope); err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(request.Body)
	return request, vendortest.Seen{
		Method: request.Method, Host: request.URL.Host, Path: request.URL.Path, Query: request.URL.RawQuery,
		Header: request.Header, Body: body,
	}
}

func TestAC109ASchedulerRequestCarriesNoChecksumAndVerifiesWhileS3SignsAsBefore(t *testing.T) {
	scope := s3Scope()
	scope.Service, scope.NoChecksum = "scheduler", true
	request, seen := signed(t, scope, "https://scheduler.us-east-1.amazonaws.com/schedules/route-a")
	check := vendortest.SigV4{AccessKey: scope.AccessKey, Secret: scope.Secret, Region: scope.Region, Service: "scheduler"}
	if request.Header.Get(sigv4.HeaderChecksumSHA256) != "" || check.Verify(seen) != nil {
		t.Errorf("the scheduler request carries %v and verifies %v", request.Header, check.Verify(seen))
	}
	s3, _ := signed(t, s3Scope(), "https://bucket.example.amazonaws.com/key")
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=content-type;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date, " +
		"Signature=39187a60f175b531580ebc6dc3f66af913c64f3af110abe6eced95dfa11a7de9"
	if got := s3.Header.Get("Authorization"); got != want || s3.Header.Get(sigv4.HeaderChecksumSHA256) == "" {
		t.Errorf("the S3 request is signed %s", got)
	}
}
