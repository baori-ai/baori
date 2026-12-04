package connections_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const (
	myDriver    = "mysql"
	apiConn     = "api"
	hostA       = "api.a.example"
	fakesDriver = "fakes"
)

type stubNetwork struct{ sent []string }

func (s *stubNetwork) RoundTrip(request *http.Request) (*http.Response, error) {
	s.sent = append(s.sent, request.URL.Host)
	response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: request}
	if request.URL.Host == hostA && request.URL.Path == "/moved" {
		response.StatusCode = http.StatusFound
		response.Header.Set("Location", "https://api.b.example/landing")
	}
	return response, nil
}

func get(t *testing.T, url string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return request
}

func twoConnections() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		"a":         {Driver: connections.DriverHTTP, Hosts: []string{hostA}},
		"b":         {Driver: connections.DriverHTTP, Hosts: []string{"api.b.example"}},
		"bare":      {Driver: connections.DriverHTTP},
		fakesDriver: {Driver: fakesDriver},
	}}
}

func TestAc9EachConnectionReachesOnlyItsOwnHosts(t *testing.T) {
	cases := []struct {
		name, connection, url string
		refused               bool
	}{
		{"its own host", "a", "https://api.a.example/orders", false},
		{"its own host in capitals", "a", "https://API.A.example/orders", false},
		{"a host listed only on another connection", "a", "https://api.b.example/", true},
		{"a subdomain", "a", "https://eu.api.a.example/", true},
		{"an IPv4 literal", "a", "https://203.0.113.7/", true},
		{"an IPv6 literal", "a", "https://[2001:db8::1]/", true},
		{"a connection with no hosts", "bare", "https://api.a.example/", true},
		{"a connection on fakes", fakesDriver, "https://api.a.example/", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			network := &stubNetwork{}
			client := &http.Client{Transport: twoConnections().Transport(tc.connection, network)}
			response, err := client.Do(get(t, tc.url))
			if response != nil {
				_ = response.Body.Close()
			}
			if errors.Is(err, connections.ErrHostRefused) != tc.refused {
				t.Fatalf("refused must be %v, got %v", tc.refused, err)
			}
			if tc.refused && len(network.sent) != 0 {
				t.Fatalf("a refused request must never reach the network, sent %v", network.sent)
			}
		})
	}
}

func TestAc9ARedirectToAnotherHostIsRefusedAfterTheFirstHop(t *testing.T) {
	network := &stubNetwork{}
	client := &http.Client{Transport: twoConnections().Transport("a", network)}
	response, err := client.Do(get(t, "https://api.a.example/moved"))
	if response != nil {
		_ = response.Body.Close()
	}
	if !errors.Is(err, connections.ErrHostRefused) {
		t.Fatalf("the redirect target must be refused, got %v", err)
	}
	if len(network.sent) != 1 || network.sent[0] != hostA {
		t.Fatalf("only the first hop may be sent, sent %v", network.sent)
	}
}

func TestAc9TheRefusalNamesTheConnectionAndItsHosts(t *testing.T) {
	err := twoConnections().Reach("a", "api.b.example")
	want := "connection a may reach only api.a.example, not api.b.example"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want %q, got %v", want, err)
	}
}

// localDatabases is a postgres and a mysql connection whose declared host is written as this machine's address, and an
// http connection beside them.
func localDatabases() *connections.Table {
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{
		"pg": {
			Driver: dbDriver, Hosts: []string{mailLoopback}, Postgres: &connections.Postgres{Host: mailLoopback, Port: 5432},
		},
		"my":    {Driver: myDriver, Hosts: []string{mailLoopback}, MySQL: &connections.MySQL{Host: mailLoopback, Port: 3306}},
		apiConn: {Driver: connections.DriverHTTP, Hosts: []string{mailLoopback, hostA}},
	}}
}

// @obligation AC-1206
func TestAC1206ADatabaseDeclaredOnThisMachinesAddressPassesTheFenceAtItsHostAndPort(t *testing.T) {
	table := localDatabases()
	for connection, port := range map[string]string{"pg": "5432", "my": "3306"} {
		if err := table.Reach(connection, mailLoopback); err != nil {
			t.Fatalf("%s: the declared database address was refused: %v", connection, err)
		}
		dialer := &pipeDial{}
		made, err := table.DialDatabase(context.Background(), connections.Fence{Dial: dialer.dial}, connection,
			net.JoinHostPort(mailLoopback, port))
		if err != nil {
			t.Fatalf("%s: the declared host and port were not dialled: %v", connection, err)
		}
		_ = made.Close()
		if !slices.Equal(dialer.dialed, []string{mailLoopback + ":" + port}) {
			t.Fatalf("%s: dialled %v", connection, dialer.dialed)
		}
	}
}

// @obligation AC-1207
func TestAC1207AnHTTPReachNeverGetsTheDatabaseException(t *testing.T) {
	table := localDatabases()
	for _, connection := range []string{"pg", "my"} {
		if err := table.ReachHTTP(connection, mailLoopback); !errors.Is(err, connections.ErrHostRefused) {
			t.Errorf("%s: got %v, want the declared database address refused for an http reach", connection, err)
		}
	}
}

// @obligation AC-1207
func TestAC1207EveryOtherPrivateDestinationIsStillRefused(t *testing.T) {
	table := localDatabases()
	refusedHosts := []struct{ connection, host string }{
		{apiConn, mailLoopback},
		{apiConn, "10.0.0.5"},
		{"pg", "10.0.0.5"},
		{"pg", "127.0.0.2"},
		{"my", "::1"},
		{"nobody", mailLoopback},
	}
	for _, tc := range refusedHosts {
		if err := table.Reach(tc.connection, tc.host); !errors.Is(err, connections.ErrHostRefused) {
			t.Fatalf("%s reaching %s: want refused, got %v", tc.connection, tc.host, err)
		}
	}
	for connection, address := range map[string]string{"pg": "127.0.0.1:5433", "my": "127.0.0.1:22"} {
		dialer := &pipeDial{}
		_, err := table.DialDatabase(context.Background(), connections.Fence{Dial: dialer.dial}, connection, address)
		if !errors.Is(err, connections.ErrFenced) || len(dialer.dialed) != 0 {
			t.Fatalf("%s on %s: want fenced with nothing dialled, got %v %v", connection, address, err, dialer.dialed)
		}
	}
	for _, connection := range []string{"pg", apiConn} {
		network := &stubNetwork{}
		client := &http.Client{Transport: table.Transport(connection, network)}
		response, err := client.Do(get(t, "https://127.0.0.1:5432/"))
		if response != nil {
			_ = response.Body.Close()
		}
		if !errors.Is(err, connections.ErrHostRefused) || len(network.sent) != 0 {
			t.Fatalf("%s over http to the database address: want refused before sending, got %v %v", connection, err,
				network.sent)
		}
	}
}
