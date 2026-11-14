package vendortest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Resolver answers each lookup of a host with the next of its scripted addresses, the last one repeating, and
// counts the lookups. Answering a public address first and loopback after is a rebinding resolver.
type Resolver struct {
	mu      sync.Mutex
	answers map[string][][]netip.Addr
	lookups map[string]int
}

// NewResolver makes a resolver with no host known.
func NewResolver() *Resolver {
	return &Resolver{answers: map[string][][]netip.Addr{}, lookups: map[string]int{}}
}

// Answer scripts the addresses of a host, one list per lookup in order.
func (r *Resolver) Answer(host string, answers ...string) *Resolver {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, answer := range answers {
		r.answers[host] = append(r.answers[host], []netip.Addr{netip.MustParseAddr(answer)})
	}
	return r
}

// Lookups is how many times a host was looked up.
func (r *Resolver) Lookups(host string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lookups[host]
}

// LookupNetIP answers the next scripted addresses of a host, or a not-found error for a host it does not know.
func (r *Resolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	scripted := r.answers[host]
	if len(scripted) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	at := r.lookups[host]
	r.lookups[host]++
	return scripted[min(at, len(scripted)-1)], nil
}

// pipes is a listener whose connections are in-memory pipes.
type pipes struct {
	accepted chan net.Conn
	done     chan struct{}
	once     sync.Once
	open     atomic.Int64
}

// address is where every in-memory connection says it leads.
func address() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(203, 0, 113, 10), Port: 443}
}

func newPipes() *pipes {
	return &pipes{accepted: make(chan net.Conn), done: make(chan struct{})}
}

func (p *pipes) dial() (net.Conn, error) {
	p.open.Add(1)
	client, server := connected(&p.open)
	select {
	case p.accepted <- server:
		return client, nil
	case <-p.done:
		_ = client.Close()
		return nil, ErrClosed
	}
}

func (p *pipes) Accept() (net.Conn, error) {
	select {
	case connection := <-p.accepted:
		return connection, nil
	case <-p.done:
		return nil, ErrClosed
	}
}

func (p *pipes) Close() error {
	p.once.Do(func() { close(p.done) })
	return nil
}

func (p *pipes) Addr() net.Addr {
	return address()
}

// certify makes a self-signed certificate for the hosts and the pool that trusts it.
func certify(hosts []string) (tls.Certificate, *x509.CertPool) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "vendortest"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		DNSNames:              hosts,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, _ := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	parsed, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, roots
}
