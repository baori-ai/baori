package connections

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Server is the one place a connection's live requests go: a scheme, a host and a port, and whether that host may
// answer with an address on this machine.
type Server struct {
	Scheme   string
	Host     string
	Port     int
	Loopback bool
}

// ServerOf reads a declared address as the one server it names, with the scheme's own port when it names none.
func ServerOf(address *url.URL, loopback bool) Server {
	return Server{
		Scheme: address.Scheme, Host: strings.ToLower(address.Hostname()), Port: mcpDoor(address).Ports[0],
		Loopback: loopback,
	}
}

type exact struct {
	connection string
	server     Server
	next       http.RoundTripper
}

// RoundTrip refuses a request, a redirect included, to any host but the declared one before anything is sent.
func (e exact) RoundTrip(request *http.Request) (*http.Response, error) {
	if !strings.EqualFold(request.URL.Hostname(), e.server.Host) {
		return nil, fmt.Errorf("%w: connection %s may reach only %s, not %s", ErrFenced, e.connection, e.server.Host,
			request.URL.Hostname())
	}
	return e.next.RoundTrip(request)
}

// Exact is the fenced network of a connection that reaches one declared server, such as a model service or a trace
// collector: only that host, among the connection's compiled hosts, on that scheme and port. A private address is
// reached only there, and this machine only when the server allows it, as a collector may and a model service may not.
func (t *Table) Exact(connection string, fence Fence, limit int64, server Server) http.RoundTripper {
	open := fence
	open.private = true
	open.loopback = open.loopback || server.Loopback
	door := Door{Scheme: server.Scheme, Ports: []int{server.Port}}
	return exact{connection: connection, server: server, next: t.Transport(connection, doorway{
		connection: connection, door: door, limit: limit, next: open.transport(connection),
	})}
}
