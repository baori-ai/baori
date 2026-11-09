package connections

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ErrHostRefused marks a request the guard refused because its host is not one its connection may reach.
var ErrHostRefused = errors.New("the host is refused")

// Reach checks one host against a connection's own compiled hosts, by exact name. An IP literal, a subdomain, another
// connection's host and any host of a connection with no hosts are refused, with a sentence naming the connection.
func (t *Table) Reach(connection, host string) error {
	name := strings.TrimSuffix(strings.ToLower(host), ".")
	if _, err := netip.ParseAddr(strings.Trim(name, "[]")); err == nil {
		return fmt.Errorf("%w: connection %s may not reach the address %s, only the host names it lists",
			ErrHostRefused, connection, host)
	}
	if len(t.Hosts(connection)) == 0 {
		return fmt.Errorf("%w: connection %s lists no hosts, so it reaches nothing, not even %s",
			ErrHostRefused, connection, host)
	}
	if t.Allows(connection, name) {
		return nil
	}
	return fmt.Errorf("%w: connection %s may reach only %s, not %s. Add the host to its hosts in "+
		"config/connections.ts and build again", ErrHostRefused, connection, strings.Join(t.Hosts(connection), ", "), host)
}

// egress is a transport that sends a request only to a host its connection may reach. A redirect is a new request
// through the same transport, so a redirect target is checked like any host.
type egress struct {
	table      *Table
	connection string
	next       http.RoundTripper
}

// RoundTrip refuses a request to a host outside the connection's hosts before anything is sent.
func (e egress) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := e.table.Reach(e.connection, request.URL.Hostname()); err != nil {
		return nil, err
	}
	response, err := e.next.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("connection %s: %w", e.connection, err)
	}
	return response, nil
}

// Transport wraps the network a live connection uses, so it reaches only the connection's own compiled hosts.
func (t *Table) Transport(connection string, next http.RoundTripper) http.RoundTripper {
	return egress{table: t, connection: connection, next: next}
}
