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
// The one exception is a postgres or mysql connection with statements: its one declared database host passes even
// when it is an address, private or this machine (D-01M7FQ248C345J75P45NASSZ2Q). DialDatabase then binds the call to
// that host and its declared port; no other address and no other connection gets the exception.
func (t *Table) Reach(connection, host string) error {
	if t.declaredDatabase(connection, host) {
		return nil
	}
	return t.reachListed(connection, host)
}

// declaredDatabase says a host is exactly the one database host a postgres or mysql connection with statements
// declares. Anything else, including an empty host, says false, so the fence stays shut.
func (t *Table) declaredDatabase(connection, host string) bool {
	database := t.Connections[connection].database()
	if database == nil || database.Host == "" {
		return false
	}
	return bare(host) == bare(database.Host)
}

func bare(host string) string {
	return strings.Trim(strings.TrimSuffix(strings.ToLower(host), "."), "[]")
}

// ReachHTTP is Reach for an http call, a redirect, a channel or a model base: the listed host names only, never the
// database exception, which belongs to DialDatabase and the step host check.
func (t *Table) ReachHTTP(connection, host string) error {
	return t.reachListed(connection, host)
}

// reachListed is Reach without the database exception: the connection's own listed host names only.
func (t *Table) reachListed(connection, host string) error {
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

// RoundTrip refuses a request to a host outside the connection's hosts before anything is sent. A database is never
// spoken to over http, so the database exception of Reach does not apply here.
func (e egress) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := e.table.reachListed(e.connection, request.URL.Hostname()); err != nil {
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
