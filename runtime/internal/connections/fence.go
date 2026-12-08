package connections

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/transit"
)

// ErrFenced marks a live request the fence refused before any byte of it was sent: an address on this machine or a
// private network, a scheme or a port the connection does not declare, or a host that does not resolve.
var ErrFenced = errors.New("the fence refused the request before sending it")

// Resolver looks the addresses of a host up. The system resolver is used when a fence names none.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Fence is the network every live request crosses: the resolver it checks addresses with, how it dials a checked
// address, and the certificates it trusts. Its zero value is the system's, with every same-machine address refused,
// for a vendor destination. Agreements records what each TLS connection agreed; nil records into the process's shared
// recorder. A fence for a Baori or Egret destination is made with ForBaori, so the caller declares the class.
type Fence struct {
	Resolver   Resolver
	Dial       func(ctx context.Context, network, address string) (net.Conn, error)
	Roots      *x509.CertPool
	Agreements transit.Recorder
	loopback   bool
	private    bool
	baori      *tls.Config
}

// ForBaori is the fence of a Baori or Egret destination, such as a peer or the server's Egret: every TLS connection
// it makes is TLS 1.3 only with the suite's post-quantum key exchange, so a server that offers less fails at the
// handshake. The class is the caller's to declare; it is never guessed from a host name.
func (f Fence) ForBaori(s *suite.Suite) (Fence, error) {
	config, err := transit.ForBaori(s, f.Roots)
	if err != nil {
		return Fence{}, err
	}
	f.baori = config
	return f, nil
}

// BaoriTransport is the fenced transport of a Baori or Egret destination under a name, as Transport is for a vendor
// one, with TLS 1.3 only and the suite's key exchange.
func (f Fence) BaoriTransport(name string, s *suite.Suite) (*http.Transport, error) {
	baori, err := f.ForBaori(s)
	if err != nil {
		return nil, err
	}
	return baori.transport(name), nil
}

// tlsFor is the client TLS setting of the fence and the class it records: the Baori one when the fence was made with
// ForBaori, else the vendor one.
func (f Fence) tlsFor() (*tls.Config, transit.Class) {
	if f.baori != nil {
		return f.baori.Clone(), transit.ClassBaori
	}
	return transit.Vendor(f.Roots), transit.ClassVendor
}

// OpenLoopbackForTests is the test-only switch that lets a fence reach a loopback address, for the offline fixtures.
// No connection setting, project configuration or connections file key reaches it.
func OpenLoopbackForTests(fence Fence) Fence {
	fence.loopback = true
	return fence
}

// schemeHTTPS is the scheme every live request of a connection other than mcp uses.
const schemeHTTPS = "https"

func cgnat(address netip.Addr) bool {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), 10).Contains(address)
}

// refusal names why an address may not be reached, or is empty for a public address and for a private one the
// fence was opened to.
func (f Fence) refusal(address netip.Addr) string {
	address = address.Unmap()
	if f.private && (address.IsPrivate() || cgnat(address)) {
		return ""
	}
	return f.closed(address)
}

func (f Fence) closed(address netip.Addr) string {
	switch {
	case address.IsLoopback() && !f.loopback:
		return "a loopback address on this machine"
	case address.IsLoopback():
		return ""
	case address.IsUnspecified():
		return "an unspecified address"
	case address.IsMulticast():
		return "a multicast address"
	case address.IsLinkLocalUnicast():
		return "a link-local address"
	case address.IsPrivate() || cgnat(address) || !address.IsGlobalUnicast():
		return "a private address"
	}
	return reserved(address)
}

// addresses looks a host up once, or reads it as the address it is, with no address refused yet.
func (f Fence) addresses(ctx context.Context, connection, host string) ([]netip.Addr, error) {
	if literal, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{literal}, nil
	}
	var resolver Resolver = net.DefaultResolver
	if f.Resolver != nil {
		resolver = f.Resolver
	}
	found, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(found) == 0 {
		return nil, fmt.Errorf("%w: connection %s: the host %s does not resolve", ErrFenced, connection, host)
	}
	return found, nil
}

func (f Fence) resolve(ctx context.Context, connection, host string) ([]netip.Addr, error) {
	found, err := f.addresses(ctx, connection, host)
	if err != nil {
		return nil, err
	}
	for _, address := range found {
		if why := f.refusal(address); why != "" {
			return nil, fmt.Errorf("%w: connection %s: the host %s answers %s, which a live run never "+
				"reaches", ErrFenced, connection, host, why)
		}
	}
	return found, nil
}

// dialer resolves a host once, checks every address it answers and dials the checked address itself, so no second
// lookup reaches the dial. The host name stays the TLS name, as the transport sets it from the request.
func (f Fence) dialer(connection string) func(ctx context.Context, network, address string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("%w: connection %s: the address %s cannot be read", ErrFenced, connection, address)
		}
		pinned, err := f.resolve(ctx, connection, host)
		if err != nil {
			return nil, err
		}
		var last error
		for _, address := range pinned {
			if why := f.refusal(address); why != "" {
				return nil, fmt.Errorf("%w: connection %s: %s is %s, which a live run never reaches", ErrFenced,
					connection, host, why)
			}
			made, err := f.dial(ctx, network, net.JoinHostPort(address.Unmap().String(), port))
			if err == nil {
				return made, nil
			}
			last = err
		}
		return nil, last
	}
}

func (f Fence) dial(ctx context.Context, network, address string) (net.Conn, error) {
	if f.Dial != nil {
		return f.Dial(ctx, network, address)
	}
	var plain net.Dialer
	return plain.DialContext(ctx, network, address)
}

// Door is the scheme and the ports a connection's live requests may use.
type Door struct {
	Scheme string
	Ports  []int
}

func (d Door) admits(address *url.URL) bool {
	port := address.Port()
	if port == "" {
		port = map[string]string{schemeHTTPS: "443", "http": "80"}[address.Scheme]
	}
	number, err := strconv.Atoi(port)
	return address.Scheme == d.Scheme && err == nil && slices.Contains(d.Ports, number)
}

// DoorOf is the scheme and ports of a connection: an mcp connection's own address, else https on the ports its live
// policy declares, 443 when it declares none.
func (t *Table) DoorOf(name string) Door {
	connection := t.Connections[name]
	if connection.Mail != nil {
		return mailDoor(connection.Mail)
	}
	if connection.Postgres != nil {
		return postgresDoor(connection.Postgres)
	}
	if connection.MySQL != nil {
		return mysqlDoor(connection.MySQL)
	}
	address, ok := connection.Settings["url"].(string)
	if parsed, err := url.Parse(address); ok && err == nil && connection.Driver == DriverMCP {
		return mcpDoor(parsed)
	}
	return Door{Scheme: schemeHTTPS, Ports: t.Policy(name).Ports}
}

func mcpDoor(address *url.URL) Door {
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		port = map[string]int{schemeHTTPS: 443, "http": 80}[address.Scheme]
	}
	return Door{Scheme: address.Scheme, Ports: []int{port}}
}

type doorway struct {
	connection string
	door       Door
	limit      int64
	next       http.RoundTripper
}

// RoundTrip refuses a request whose scheme or port the connection does not declare, before anything is sent, and
// caps the answer it reads.
func (d doorway) RoundTrip(request *http.Request) (*http.Response, error) {
	if !d.door.admits(request.URL) {
		return nil, fmt.Errorf("%w: connection %s may use only %s on port %v, not %s://%s", ErrFenced, d.connection,
			d.door.Scheme, d.door.Ports, request.URL.Scheme, request.URL.Host)
	}
	response, err := d.next.RoundTrip(request)
	if err != nil || d.limit <= 0 {
		return response, err
	}
	return capAnswer(d.connection, response, d.limit)
}

// Network is the fenced network of one connection under its egress: one lookup checked and pinned per dial, no proxy
// read from the environment, only the declared scheme and ports, and an answer no larger than the limit, none when
// the limit is zero. Every live request of the connection crosses it. No connection is kept once its answer is read,
// so a network no one holds leaves nothing open, and Go never replays a request on a reused connection. A mail
// connection's network is https on 443, which only its hosted sign-in's token calls cross.
func (t *Table) Network(connection string, fence Fence, limit int64) http.RoundTripper {
	door := t.DoorOf(connection)
	if door.Scheme == schemeMail {
		door = Door{Scheme: schemeHTTPS, Ports: []int{443}}
	}
	return t.Transport(connection, doorway{
		connection: connection, door: door, limit: limit,
		next: fence.transport(connection),
	})
}

// Transport is the fenced transport under a name, which the fence's refusals name: one lookup per dial with every
// address it answers checked and the checked address dialled, no proxy read from the environment, TLS 1.2 or later
// under the fence's roots, and no connection kept. It admits any scheme and port; a caller limits those itself, as a
// delivery sender keeps to https.
func (f Fence) Transport(name string) *http.Transport {
	return f.transport(name)
}

func (f Fence) transport(connection string) *http.Transport {
	config, class := f.tlsFor()
	return &http.Transport{
		Proxy:                  nil,
		DialContext:            f.dialer(connection),
		TLSClientConfig:        transit.Watch(config, class, f.Agreements),
		TLSHandshakeTimeout:    10 * time.Second,
		MaxResponseHeaderBytes: 1 << 16,
		ForceAttemptHTTP2:      true,
		DisableKeepAlives:      true,
	}
}
