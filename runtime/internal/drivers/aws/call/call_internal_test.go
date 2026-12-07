package call

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

const (
	customerRegion = "eu-west-3"
	iamGlobal      = "https://iam.amazonaws.com"
	localSeam      = "http://127.0.0.1:1"
	iamService     = "iam"
)

// scopeOf builds a request without sending it and gives its host and the credential scope its Authorization header
// carries, the part after the access key and the date. Fake credentials only; the header itself is never printed.
func scopeOf(t *testing.T, client *Client) (string, string) {
	t.Helper()
	client.Credentials = func(key string) string {
		return map[string]string{KeyAccess: "fake-access", KeySecret: "fake-secret"}[key]
	}
	client.Clock = scheduler.NewManualClock(time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC))
	built, err := client.build(context.Background(), Request{Method: http.MethodPost, Path: "/"})
	if err != nil {
		t.Fatalf("building the request failed: %v", err)
	}
	header := built.Header.Get("Authorization")
	start := strings.Index(header, "Credential=fake-access/20261123")
	end := strings.Index(header, "aws4_request")
	if start < 0 || end < start {
		t.Fatal("the Authorization header carries no credential scope")
	}
	return built.URL.Host, header[start+len("Credential=fake-access/20261123") : end+len("aws4_request")]
}

func TestAC1AGlobalIAMRequestWithNoSeamIsSignedForUSEast1(t *testing.T) {
	host, scope := scopeOf(t, &Client{
		Settings: aws.Settings{Region: customerRegion}, Host: iamService, Service: iamService, Global: iamGlobal,
	})
	if host != "iam.amazonaws.com" || scope != "/us-east-1/iam/aws4_request" {
		t.Fatalf("a global IAM request went to %q signed as %q", host, scope)
	}
}

func TestAC2ARegionalLambdaRequestIsSignedForItsOwnRegion(t *testing.T) {
	host, scope := scopeOf(t, &Client{Settings: aws.Settings{Region: customerRegion}, Host: "lambda", Service: "lambda"})
	if host != "lambda.eu-west-3.amazonaws.com" || scope != "/eu-west-3/lambda/aws4_request" {
		t.Fatalf("a regional lambda request went to %q signed as %q", host, scope)
	}
}

func TestAC3AnIAMRequestThroughTheSeamKeepsTheClientsRegion(t *testing.T) {
	host, scope := scopeOf(t, &Client{
		Settings: aws.Settings{Region: customerRegion, Endpoint: localSeam}, Host: iamService, Service: iamService,
		Global: iamGlobal,
	})
	if host != "127.0.0.1:1" || scope != "/eu-west-3/iam/aws4_request" {
		t.Fatalf("an IAM request through the seam went to %q signed as %q", host, scope)
	}
}

// Guard refuses nothing outside a test run, so an unreadable endpoint reaches build there; build refuses it by name.
func TestAnUnreadableAddressIsRefusedBeforeAnythingIsSigned(t *testing.T) {
	client := &Client{Settings: aws.Settings{Endpoint: "http://127.0.0.1:1/%zz"}, Host: "s3", Service: "s3"}
	built, err := client.build(context.Background(), Request{Method: http.MethodGet, Path: "/"})
	if built != nil || err == nil || !strings.Contains(err.Error(), "the s3 address cannot be read") {
		t.Fatalf("an unreadable address gave %v %v", built, err)
	}
}

// Today every global host is signed for us-east-1, so the aws-cn and aws-us-gov partitions, whose global IAM hosts
// sign for other regions, are a known limit (docs/drivers/aws.md). This pins that behaviour until it is solved.
func TestAGlobalRequestFromAnotherPartitionIsStillSignedForUSEast1Today(t *testing.T) {
	_, scope := scopeOf(t, &Client{
		Settings: aws.Settings{Region: "cn-north-1"}, Host: iamService, Service: iamService, Global: iamGlobal,
	})
	if scope != "/us-east-1/iam/aws4_request" {
		t.Fatalf("a global request from another partition was signed as %q", scope)
	}
}
