package aws_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
)

const sampleEndpoint = "http://localhost:7001"

// Proves AC-6.
func TestAC6AnEmptyEndpointTargetsRealAWSAndASetEndpointIsVerbatim(t *testing.T) {
	production := aws.From(func(string) string { return "" }, "eu-west-1")
	if got := production.EndpointFor("rds-data"); got != "https://rds-data.eu-west-1.amazonaws.com" {
		t.Fatalf("an empty endpoint reached %q, not the real regional AWS host", got)
	}
	if got := production.EndpointFor("scheduler"); got != "https://scheduler.eu-west-1.amazonaws.com" {
		t.Fatalf("an empty endpoint reached %q for a second service", got)
	}
	overridden := aws.From(func(key string) string {
		if key == aws.EndpointKey {
			return sampleEndpoint
		}
		return ""
	}, "eu-west-1")
	if got := overridden.EndpointFor("rds-data"); got != sampleEndpoint {
		t.Fatalf("a set endpoint reached %q, not the endpoint verbatim", got)
	}
	if got := overridden.EndpointFor("scheduler"); got != sampleEndpoint {
		t.Fatalf("a set endpoint is not threaded verbatim to every client; reached %q", got)
	}
}

func TestAC6ANilEnvReaderIsAnEmptyEndpoint(t *testing.T) {
	settings := aws.From(nil, "us-east-1")
	if settings.Endpoint != "" {
		t.Fatalf("a nil reader gave the endpoint %q", settings.Endpoint)
	}
	if got := settings.EndpointFor("rds-data"); got != "https://rds-data.us-east-1.amazonaws.com" {
		t.Fatalf("a nil reader reached %q", got)
	}
}

// @obligation AC-67
func TestEndpointMustBeLocalInTests(t *testing.T) {
	for _, endpoint := range []string{
		"", "https://lambda.eu-west-1.amazonaws.com", "http://10.0.0.8:4566", "ftp://[::1]",
		"http://%zz",
	} {
		err := aws.Settings{Region: "eu-west-1", Endpoint: endpoint}.Guard()
		if !errors.Is(err, aws.ErrNotLocal) {
			t.Fatalf("a test run with the endpoint %q was let through: %v", endpoint, err)
		}
		if strings.Contains(err.Error(), "amazonaws") {
			t.Fatalf("the refusal names the address it refused: %v", err)
		}
	}
	for _, endpoint := range []string{sampleEndpoint, "http://127.0.0.1:14566", "https://[::1]:443"} {
		if err := (aws.Settings{Endpoint: endpoint}).Guard(); err != nil {
			t.Fatalf("the local endpoint %q was refused: %v", endpoint, err)
		}
	}
}
