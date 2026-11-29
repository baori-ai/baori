package rest

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"testing"
)

// ErrNotLocal refuses a call from a test run whose host is not this machine, so a test never reaches a real cloud.
var ErrNotLocal = errors.New("a test run reaches a cloud only through a local endpoint")

// Local says whether an address is http or https on localhost or a loopback address.
func Local(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch parsed.Scheme {
	case "http", "https":
	default:
		return false
	}
	if parsed.Hostname() == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(parsed.Hostname())
	return err == nil && ip.Unmap().IsLoopback()
}

// guard refuses the client when this process is a test run and its host is not local. Outside a test run it refuses
// nothing, so production reaches the provider's real host.
func (c *Client) guard() error {
	return c.guardIn(testing.Testing())
}

func (c *Client) guardIn(inTest bool) error {
	if !inTest || Local(c.Base) {
		return nil
	}
	return fmt.Errorf("%w: the %s address is %q; set %s to the local fake", ErrNotLocal, c.Provider, c.Base,
		c.EndpointKey)
}
