package aws_test

import (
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
