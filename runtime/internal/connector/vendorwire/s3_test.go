package vendorwire_test

import (
	"errors"
	"net/url"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
)

const (
	bucket       = "example-reports"
	virtualHost  = "https://example-reports.s3.eu-west-1.amazonaws.com/"
	endpointHost = "https://objects.example-storage.com/"
)

func address(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestAC66TheBucketLeavesAVirtualPathAndStaysFirstInAPathStyleOne(t *testing.T) {
	path := vendorwire.AddressingPath
	for raw, want := range map[string][2]string{
		virtualHost + bucket + "/reports%2F2026%2Fa%20b.csv": {vendorwire.AddressingVirtual, "/reports/2026/a%20b.csv"},
		virtualHost + bucket: {vendorwire.AddressingVirtual, "/"},
		endpointHost + bucket + "/reports%2F2026%2Fnov.csv":   {path, "/example-reports/reports/2026/nov.csv"},
		endpointHost + bucket:                                 {path, "/example-reports"},
		endpointHost + bucket + "/folder%2F":                  {path, "/example-reports/folder/"},
		endpointHost + bucket + "/caf%C3%A9%2B%21%28x%29.txt": {path, "/" + bucket + "/caf%C3%A9%2B%21%28x%29.txt"},
	} {
		given := address(t, raw)
		if err := vendorwire.Bucketed(given, bucket, want[0]); err != nil || given.EscapedPath() != want[1] {
			t.Errorf("%s gave %s %v", raw, given.EscapedPath(), err)
		}
	}
}

func TestAC29AKeyOrBucketThatWouldLeaveTheConnectionsBucketIsRefused(t *testing.T) {
	for _, raw := range []string{
		endpointHost + "other-bucket/x", endpointHost, endpointHost + bucket + "/..%2Fother-bucket%2Fx",
		endpointHost + bucket + "/%2Fother-bucket", endpointHost + bucket + "/%252e%252e%2Fx",
		endpointHost + bucket + "/a%5Cb", endpointHost + bucket + "/a%2F%2Fb", endpointHost + bucket + "/a%2F.%2Fb",
		endpointHost + bucket + "/s3:%2F%2Fother-bucket", endpointHost + bucket + "/arn:aws:s3:::other-bucket",
		endpointHost + bucket + "/a%00b", endpointHost + bucket + "/a%7Fb",
	} {
		given := address(t, raw)
		if err := vendorwire.Bucketed(given, bucket, vendorwire.AddressingPath); !errors.Is(err, vendorwire.ErrObjectKey) {
			t.Errorf("%s was taken: %v", raw, err)
		}
	}
}

func TestAC29AKeyWhoseEscapeCannotBeReadIsRefused(t *testing.T) {
	given := &url.URL{Scheme: "https", Host: "objects.example-storage.com", Path: "/x", RawPath: "/" + bucket + "/a%2"}
	if err := vendorwire.Bucketed(given, bucket, vendorwire.AddressingPath); !errors.Is(err, vendorwire.ErrObjectKey) {
		t.Fatalf("a broken escape was taken: %v", err)
	}
}

func TestAC29AVirtualHostOfAnotherBucketOrNoAddressingIsRefused(t *testing.T) {
	other := address(t, "https://other-bucket.s3.eu-west-1.amazonaws.com/"+bucket+"/x")
	if err := vendorwire.Bucketed(other, bucket, vendorwire.AddressingVirtual); !errors.Is(err, vendorwire.ErrObjectKey) {
		t.Fatalf("another bucket's host was taken: %v", err)
	}
	if err := vendorwire.Bucketed(address(t, endpointHost+bucket+"/x"), bucket, ""); err == nil {
		t.Fatal("no addressing was taken")
	}
	if err := vendorwire.Bucketed(address(t, endpointHost+bucket+"/x"), "", vendorwire.AddressingPath); err == nil {
		t.Fatal("no bucket was taken")
	}
	long := make([]byte, 1025)
	for at := range long {
		long[at] = 'a'
	}
	if err := vendorwire.Bucketed(address(t, endpointHost+bucket+"/"+string(long)), bucket,
		vendorwire.AddressingPath); err == nil {
		t.Fatal("a key over 1024 bytes was taken")
	}
}
