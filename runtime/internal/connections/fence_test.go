package connections_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	vendor       = "api.vendor.test"
	pay          = "pay"
	stripeDriver = "stripe"
	private      = "private"
	urlSetting   = "url"
	https        = "https"
)

func fenced(
	t *testing.T, connection connections.Connection,
) (*vendortest.Server, *vendortest.Resolver, *connections.Table) {
	t.Helper()
	s := vendortest.New(vendor, "other.vendor.test", "localhost")
	t.Cleanup(s.Close)
	resolver := vendortest.NewResolver().Answer(vendor, "203.0.113.10")
	if connection.Driver == "" {
		connection = connections.Connection{Driver: stripeDriver, Hosts: []string{vendor}}
	}
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{pay: connection}}
	return s, resolver, table
}

func fetch(t *testing.T, transport http.RoundTripper, address string) (int, string, error) {
	t.Helper()
	request, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, address, http.NoBody)
	response, err := (&http.Client{Transport: transport}).Do(request)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, string(body), err
}

func TestAC1ARebindingHostIsDialledOnlyAtThePinnedPublicAddressFromOneLookup(t *testing.T) {
	s, resolver, table := fenced(t, connections.Connection{})
	resolver.Answer(vendor, "127.0.0.1")
	fence := connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}
	network := table.Network(pay, fence, 0)
	if status, _, err := fetch(t, network, "https://"+vendor+"/v1/x"); err != nil || status != http.StatusOK {
		t.Fatalf("the first call must reach the pinned public address, got %d %v", status, err)
	}
	if dialed := s.Dialed(); len(dialed) != 1 || dialed[0] != publicDial || resolver.Lookups(vendor) != 1 {
		t.Fatalf("one lookup and one dial at the checked address, got %v after %d", dialed, resolver.Lookups(vendor))
	}
	fresh := table.Network(pay, fence, 0)
	if _, _, err := fetch(t, fresh, "https://"+vendor+"/v1/x"); !errors.Is(err, connections.ErrFenced) ||
		!strings.Contains(err.Error(), "a loopback address on this machine") {
		t.Errorf("the rebound loopback answer must be refused, got %v", err)
	}
	if len(s.Dialed()) != 1 {
		t.Errorf("the rebound answer must never reach the dial, got %v", s.Dialed())
	}
}

func TestAC2EveryAddressOffThePublicInternetIsRefusedBeforeAByteIsSent(t *testing.T) {
	addresses := map[string]string{
		"::1": "loopback", "::ffff:127.0.0.1": "loopback", "169.254.169.254": "link-local", "10.0.0.8": private,
		"192.168.1.1": private, "100.64.0.1": private, "0.0.0.0": "unspecified", "224.0.0.1": "multicast",
		"fe80::1": "link-local", "fd00::1": private, "::": "unspecified", "ff02::1": "multicast",
		"64:ff9b::a9fe:a9fe": "embeds a link-local", "64:ff9b::7f00:1": "embeds a loopback",
		"64:ff9b:1:a9fe:a9:fe08:808:808": "embeds a link-local", "2002:a00:1::1": "embeds a private",
		"::a00:1": "embeds a private", "198.18.0.1": "special-use", "2001::1": "Teredo",
	}
	for address, why := range addresses {
		s, _, table := fenced(t, connections.Connection{})
		resolver := vendortest.NewResolver().Answer(vendor, address)
		network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
		_, _, err := fetch(t, network, "https://"+vendor+"/")
		if !errors.Is(err, connections.ErrFenced) || !strings.Contains(err.Error(), why) || len(s.Seen()) != 0 {
			t.Errorf("%s must be refused as %s with nothing sent, got %v", address, why, err)
		}
	}
}

func TestAC3AnUndeclaredPortOrPlainHTTPIsRefusedAndADeclaredPortIsReached(t *testing.T) {
	s, resolver, table := fenced(t, connections.Connection{})
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	for _, address := range []string{"http://" + vendor + "/", "https://" + vendor + ":8443/"} {
		if _, _, err := fetch(t, network, address); !errors.Is(err, connections.ErrFenced) {
			t.Errorf("%s must be refused by the fence, got %v", address, err)
		}
	}
	ports := connections.Connection{
		Driver: stripeDriver, Hosts: []string{vendor}, Live: &connections.Live{Ports: []int{8443}},
	}
	table.Connections[pay] = ports
	network = table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	if status, _, err := fetch(t, network, "https://"+vendor+":8443/"); err != nil || status != http.StatusOK {
		t.Errorf("a declared port must be reached, got %d %v", status, err)
	}
	for _, address := range []string{"https://203.0.113.10/", "https://evil.test/"} {
		if _, _, err := fetch(t, network, address); !errors.Is(err, connections.ErrHostRefused) {
			t.Errorf("%s must still be refused by the host list, got %v", address, err)
		}
	}
	if len(s.Seen()) != 1 {
		t.Errorf("only the declared port must be reached, got %d requests", len(s.Seen()))
	}
}

func TestAC27TheProxyOfTheEnvironmentReceivesNothing(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	s, resolver, table := fenced(t, connections.Connection{})
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	if _, _, err := fetch(t, network, "https://"+vendor+"/"); err != nil || proxied.Load() != 0 {
		t.Errorf("the call must reach the pinned address and never the proxy, got %v and %d", err, proxied.Load())
	}
	if dialed := s.Dialed(); len(dialed) != 1 || dialed[0] != publicDial {
		t.Errorf("the call must dial the pinned address, got %v", dialed)
	}
}

func TestAC28LocalhostIsRefusedWithoutTheTestOnlySwitchAndOpensWithIt(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "[::1]"} {
		literal := connections.Connection{
			Driver: "mcp", Hosts: []string{strings.Trim(host, "[]")},
			Settings: map[string]any{urlSetting: "https://" + host + "/mcp"},
		}
		_, _, table := fenced(t, literal)
		opened := table.Network(pay, connections.OpenLoopbackForTests(connections.Fence{}), 0)
		if _, _, err := fetch(t, opened, "https://"+host+"/mcp"); !errors.Is(err, connections.ErrHostRefused) {
			t.Errorf("the address %s must be refused even with the switch, got %v", host, err)
		}
	}
	for _, host := range []string{"localhost"} {
		name := strings.Trim(host, "[]")
		local := connections.Connection{
			Driver: "mcp", Hosts: []string{name},
			Settings: map[string]any{urlSetting: "https://" + host + "/mcp"},
		}
		s, _, table := fenced(t, local)
		resolver := vendortest.NewResolver().Answer("localhost", "127.0.0.1")
		fence := connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}
		if _, _, err := fetch(t, table.Network(pay, fence, 0), "https://"+host+"/mcp"); !errors.Is(err,
			connections.ErrFenced) {
			t.Errorf("%s must be refused in a live run, got %v", host, err)
		}
		opened := table.Network(pay, connections.OpenLoopbackForTests(fence), 0)
		if _, _, err := fetch(t, opened, "https://"+host+"/mcp"); err != nil {
			t.Errorf("%s must pass the fence with the test-only switch, got %v", host, err)
		}
	}
}

func TestAC5TheCapAcceptsExactlyNBytesAndRefusesMoreStatedOrStreamed(t *testing.T) {
	s, resolver, table := fenced(t, connections.Connection{})
	s.Script(vendortest.Answer{Size: 2048}, vendortest.Answer{Size: 2049}, vendortest.Answer{Size: 4096, Chunked: true})
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 2048)
	if _, body, err := fetch(t, network, "https://"+vendor+"/"); err != nil || len(body) != 2048 {
		t.Errorf("exactly N bytes must be accepted, got %d %v", len(body), err)
	}
	for _, kind := range []string{"stated", "streamed"} {
		if _, _, err := fetch(t, network, "https://"+vendor+"/"); !errors.Is(err, connections.ErrTooLarge) {
			t.Errorf("a %s answer past N must be refused with the size sentence, got %v", kind, err)
		}
	}
}
