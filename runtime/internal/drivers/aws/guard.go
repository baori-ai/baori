package aws

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"testing"
)

// ErrNotLocal refuses an AWS call from a test run whose endpoint is not this machine, so CI never reaches real AWS.
var ErrNotLocal = errors.New("a test run reaches AWS only through a local endpoint")

// Local says whether an endpoint is an http or https address on localhost or a loopback address.
func Local(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" {
		return true
	}
	address, err := netip.ParseAddr(host)
	return err == nil && address.Unmap().IsLoopback()
}

// Guard refuses the settings when this process is a test run and the endpoint every client would reach is not local.
// Outside a test run it refuses nothing, so production reaches the real regional host.
func (s Settings) Guard() error {
	return s.guard(testing.Testing(), sandboxBuild && os.Getenv(SandboxKey) != "")
}

// SandboxKey names the layer 3 sandbox account; it lets a test reach real AWS only in the awssandbox build.
const SandboxKey = "BAORI_AWS_SANDBOX_ACCOUNT"

func (s Settings) guard(inTest, sandbox bool) error {
	if !inTest || sandbox || Local(s.Endpoint) {
		return nil
	}
	if s.Endpoint == "" {
		return fmt.Errorf("%w: %s is empty, which is the real regional AWS host; set it to the emulator", ErrNotLocal,
			EndpointKey)
	}
	return fmt.Errorf("%w: %s is not localhost or a loopback address", ErrNotLocal, EndpointKey)
}
