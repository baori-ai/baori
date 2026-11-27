package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// @obligation AC-55
func TestShippedTargetsAreServerAndAws(t *testing.T) {
	d := defaults()
	if len(d.Targets) != 2 || d.Targets["server"] == nil || d.Targets["aws"] == nil {
		t.Fatalf("the shipped targets are %v, want server and aws", d.Targets)
	}
	image := drivers.ImageRef{Repository: runtimeRepo, Digest: "sha256:" + strings.Repeat("ab", 32)}
	for _, socket := range []string{"", "/tmp/docker.sock"} {
		engine := dockerEngine(func(key string) string {
			if key == SocketKey {
				return socket
			}
			return ""
		})
		if made, err := engine(Flags{Environment: "production"}, image); err != nil || made == nil {
			t.Fatalf("the Docker engine over %q was not made: %v", socket, err)
		}
	}
	tagged := drivers.ImageRef{Repository: "acme/agent:1"}
	if _, err := dockerEngine(func(string) string { return "" })(Flags{}, tagged); !errors.Is(err,
		imagesig.ErrTagOnly) {
		t.Fatalf("a tag-only image gave %v, want ErrTagOnly before any engine is made", err)
	}
}

func TestTheAwsTargetReadsTheCustomersCredentials(t *testing.T) {
	source := "env:CUSTOMER_"
	if driver, err := awsTarget(Options{Flags: Flags{Credentials: source}}); err != nil || driver == nil {
		t.Fatalf("the aws target gave %v, %v", driver, err)
	}
}
