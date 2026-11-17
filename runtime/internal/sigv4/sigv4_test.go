package sigv4_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The AWS Signature Version 4 test suite, first published at
// https://docs.aws.amazon.com/general/latest/gr/signature-v4-test-suite.html, which now redirects; AWS keeps the same
// suite at https://github.com/awslabs/aws-c-auth/tree/main/tests/aws-signing-test-suite/v4 (read 17 November 2026).
func suiteScope() sigv4.Scope {
	return sigv4.Scope{ //nolint:gosec // AWS's published example key, not a credential
		AccessKey: "AKIDEXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", Region: usEast,
		Service: "service", Time: time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC),
	}
}

// The S3 examples of signature calculation, published at
// https://docs.aws.amazon.com/AmazonS3/latest/API/sig-v4-header-based-auth.html: examplebucket, 24 May 2013.
func s3Scope() sigv4.Scope {
	return sigv4.Scope{ //nolint:gosec // AWS's published example key, not a credential
		AccessKey: "AKIAIOSFODNN7EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", Region: usEast,
		Service: "s3", Time: time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC),
	}
}

const (
	usEast    = "us-east-1"
	suiteHost = "example.amazonaws.com"
	suiteDate = "20150830T123600Z"
	s3Host    = "examplebucket.s3.amazonaws.com"
	s3Date    = "20130524T000000Z"
	emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

type vector struct {
	name      string
	scope     sigv4.Scope
	request   sigv4.Request
	signature string
}

func suite(method, query string, headers map[string]string, hash, signature string) vector {
	all := map[string]string{"Host": suiteHost, "X-Amz-Date": suiteDate}
	for name, value := range headers {
		all[name] = value
	}
	return vector{scope: suiteScope(), request: sigv4.Request{
		Method: method, Path: "/", Query: query, Headers: all, PayloadHash: hash,
	}, signature: signature}
}

func s3(method, path, query string, headers map[string]string, hash, signature string) vector {
	all := map[string]string{"host": s3Host, "x-amz-date": s3Date, "x-amz-content-sha256": hash}
	for name, value := range headers {
		all[name] = value
	}
	return vector{scope: s3Scope(), request: sigv4.Request{
		Method: method, Path: path, Query: query, Headers: all, PayloadHash: hash,
	}, signature: signature}
}

func vectors() []vector {
	form := "Param1=value1"
	unreserved := "-._~0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	put := "Welcome to Amazon S3."
	named := []vector{
		suite("GET", "", nil, emptyHash, "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"),
		suite("GET", query(url.Values{"Param2": {"value2"}, "Param1": {"value1"}}), nil, emptyHash,
			"b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500"),
		suite("GET", query(url.Values{unreserved: {unreserved}}), nil, emptyHash,
			"9c3e54bfcdf0b19771a7f523ee5669cdf59bc7cc0884027167c21bb143a40197"),
		suite("POST", query(url.Values{"Param1": {"value1"}}), nil, emptyHash,
			"28038455d6de14eafc1f9222cf5aa6f1a96197d7deb8263271d420d138af7f11"),
		suite("POST", "", map[string]string{
			"Content-Type": "application/x-www-form-urlencoded", "Content-Length": "13",
			"x-amz-content-sha256": sigv4.Hash([]byte(form)),
		}, sigv4.Hash([]byte(form)), "d3875051da38690788ef43de4db0d8f280229d82040bfac253562e56c3f20e0b"),
		s3("GET", "/test.txt", "", map[string]string{"range": "bytes=0-9"}, emptyHash,
			"f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"),
		s3("PUT", sigv4.EncodePath("/test$file.text"), "", map[string]string{
			"date": "Fri, 24 May 2013 00:00:00 GMT", "x-amz-storage-class": "REDUCED_REDUNDANCY",
		}, sigv4.Hash([]byte(put)), "98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd"),
		s3("GET", "/", query(url.Values{"lifecycle": {""}}), nil, emptyHash,
			"fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"),
		s3("GET", "/", query(url.Values{"max-keys": {"2"}, "prefix": {"J"}}), nil, emptyHash,
			"34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"),
	}
	names := []string{
		"get-vanilla", "get-vanilla-query-order-key-case", "get-vanilla-query-unreserved", "post-vanilla-query",
		"post-x-www-form-urlencoded", "s3 get object", "s3 put object", "s3 get bucket lifecycle", "s3 list objects",
	}
	for at := range named {
		named[at].name = names[at]
	}
	return named
}

func query(values url.Values) string {
	return sigv4.CanonicalQuery(values)
}

func TestAC28AWSPublishedSignatureVersion4VectorsMatch(t *testing.T) {
	for _, each := range vectors() {
		t.Run(each.name, func(t *testing.T) {
			got := sigv4.Sign(each.scope, each.request)
			if got.Signature != each.signature {
				t.Fatalf("signature %s, want %s", got.Signature, each.signature)
			}
			parsed, err := sigv4.Parse(sigv4.Authorization(each.scope, got))
			if err != nil || parsed.Signature != each.signature || parsed.AccessKey != each.scope.AccessKey ||
				parsed.Region != usEast || parsed.Service != each.scope.Service {
				t.Fatalf("the header did not read back: %+v %v", parsed, err)
			}
		})
	}
}

func TestAC28TheGetVanillaHeaderIsWrittenAsAWSWritesIt(t *testing.T) {
	scope := suiteScope()
	signed := sigv4.Sign(scope, vectors()[0].request)
	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, " +
		"SignedHeaders=host;x-amz-date, Signature=5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"
	if got := sigv4.Authorization(scope, signed); got != want {
		t.Fatalf("authorization %s", got)
	}
}

func TestAC28AHeaderThatIsNotSignatureVersion4IsRefused(t *testing.T) {
	for _, given := range []string{
		"Basic abc",
		"AWS4-HMAC-SHA256 Credential=AKID/20150830/us-east-1/service, SignedHeaders=host, Signature=ab",
		"AWS4-HMAC-SHA256 Credential=AKID/20150830/us-east-1/service/aws4_request, Signature=ab",
		"AWS4-HMAC-SHA256 Credential=AKID/20150830/us-east-1/service/aws4_request, SignedHeaders=host",
	} {
		if _, err := sigv4.Parse(given); !errors.Is(err, sigv4.ErrAuthorization) {
			t.Fatalf("%q was read: %v", given, err)
		}
	}
}

func TestAC28APathIsEncodedOncePerSegmentKeepingItsSlashes(t *testing.T) {
	if got := sigv4.EncodePath("/photos/a b/ሴ+~"); got != "/photos/a%20b/%E1%88%B4%2B~" {
		t.Fatalf("path %s", got)
	}
}
