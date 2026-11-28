package egressproxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// The registry the tests stand in for: httptest's TLS certificate is for example.com, so the stand-in registry
// passes a real certificate check under that name.
const (
	testRegistry = "example.com:443"
	testBuild    = "baori-build-0123456789abcdef"
	leftPad      = "https://example.com/left-pad"
)

// lockedLog is a log the proxy writes to while the test reads it.
type lockedLog struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *lockedLog) bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return bytes.Clone(l.text.Bytes())
}

// registryStandIn is the real registry's stand-in: a TLS server that answers every request with its method and path
// and records each.
type registryStandIn struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []string
}

func newRegistry(t *testing.T) *registryStandIn {
	t.Helper()
	r := &registryStandIn{}
	r.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.seen = append(r.seen, req.Method+" "+req.URL.RequestURI())
		r.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "from the registry "+req.URL.RequestURI()) //nolint:gosec // plain text to a test
	}))
	t.Cleanup(r.server.Close)
	return r
}

func (r *registryStandIn) requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.seen...)
}

// upstreamTo is a transport that reaches the stand-in registry for any address, trusting roots.
func (r *registryStandIn) upstreamTo(roots *x509.CertPool) *http.Transport {
	address := strings.TrimPrefix(r.server.URL, "https://")
	return &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}
}

// fixture is one proxy in front of the stand-in registry, with the build's client that trusts the build's CA.
type fixture struct {
	registry *registryStandIn
	log      *lockedLog
	ca       *CA
	proxy    *httptest.Server
	client   *http.Client
}

// newFixture serves a proxy; trusted says whether the proxy trusts the stand-in registry's certificate.
func newFixture(t *testing.T, trusted bool) *fixture {
	t.Helper()
	f := &fixture{registry: newRegistry(t), log: &lockedLog{}}
	ca, err := NewCA(registryName(testRegistry), time.Now())
	if err != nil {
		t.Fatalf("making the CA: %v", err)
	}
	f.ca = ca
	t.Cleanup(ca.Destroy)
	roots := x509.NewCertPool()
	if trusted {
		roots.AddCert(f.registry.server.Certificate())
	}
	f.proxy = httptest.NewServer(&Proxy{
		Registry: testRegistry, Build: testBuild, Log: f.log, CA: ca, Upstream: f.registry.upstreamTo(roots),
	})
	t.Cleanup(f.proxy.Close)
	f.client = f.buildClient(t, "")
	return f
}

// buildClient is the build's own client: it goes through the proxy and trusts the build's CA alone.
func (f *fixture) buildClient(t *testing.T, serverName string) *http.Client {
	t.Helper()
	proxyURL, _ := url.Parse(f.proxy.URL)
	roots := x509.NewCertPool()
	roots.AddCert(f.ca.Certificate())
	transport := &http.Transport{
		Proxy:           http.ProxyURL(proxyURL),
		TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: serverName, MinVersion: tls.VersionTLS12},
	}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}
}

// fetch makes one request through the proxy and gives its status and body, or status 0 when it did not get through.
func (f *fixture) fetch(t *testing.T, client *http.Client, method, target, host string, header http.Header) (int,
	string,
) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	if err != nil {
		t.Fatalf("building %s %s: %v", method, target, err)
	}
	if host != "" {
		request.Host = host
	}
	for name, values := range header {
		request.Header[name] = values
	}
	answer, err := client.Do(request)
	if err != nil {
		return 0, err.Error()
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(body)
}

// passesOrRefuses fails the test unless the request gets want and reaches the registry exactly when it is not
// refused, a refusal logged as refused.
func (f *fixture) passesOrRefuses(t *testing.T, method, target, host string, want int, refused string) {
	t.Helper()
	before := len(f.registry.requests())
	got, body := f.fetch(t, f.client, method, target, host, nil)
	if got != want {
		t.Fatalf("got %d (%s), want %d", got, body, want)
	}
	reached := len(f.registry.requests()) > before
	if reached != (refused == "") {
		t.Fatalf("reached the registry %t, want %t", reached, refused == "")
	}
	if refused != "" && !strings.Contains(strings.Join(RefusedHosts(f.log.bytes()), "|"), refused) {
		t.Fatalf("refused %v, want %q among them", RefusedHosts(f.log.bytes()), refused)
	}
}
