package connections_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

const (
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
