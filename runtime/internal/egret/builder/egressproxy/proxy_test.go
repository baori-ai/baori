package egressproxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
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

// ac18Case is one request through the proxy: what the build asks, what it gets, and what is logged as refused.
type ac18Case struct {
	name, method, target, host string
	want                       int
	refused                    string
}

func ac18Cases() []ac18Case {
	return append(fetchCases(), refusedCases()...)
}

// fetchCases are the package fetches that pass.
func fetchCases() []ac18Case {
	return []ac18Case{
		{"package metadata", http.MethodGet, leftPad, "", http.StatusOK, ""},
		{"a tarball", http.MethodGet, leftPad + "/-/left-pad-1.3.0.tgz", "", http.StatusOK, ""},
		{"a tarball head", http.MethodHead, leftPad + "/-/left-pad-1.3.0.tgz", "", http.StatusOK, ""},
		{"scoped metadata", http.MethodGet, "https://example.com/@types%2fnode", "", http.StatusOK, ""},
		{"scoped tarball", http.MethodGet, "https://example.com/@types/node/-/node-20.1.0.tgz", "", http.StatusOK, ""},
		{"the pip index", http.MethodGet, "https://example.com/simple/requests/", "", http.StatusOK, ""},
	}
}

// refusedCases are the requests that are refused.
func refusedCases() []ac18Case {
	return []ac18Case{
		{
			"a doubled slash", http.MethodGet, "https://example.com//left-pad", "", http.StatusForbidden,
			"GET //left-pad",
		},
		{
			"a long path", http.MethodGet, "https://example.com/" + strings.Repeat("a", maxPath), "",
			http.StatusForbidden, "GET an unnamed path",
		},
		{"a publish", http.MethodPut, leftPad, "", http.StatusForbidden, "PUT /left-pad"},
		{
			"an audit post", http.MethodPost, "https://example.com/-/npm/v1/security/audits", "",
			http.StatusForbidden, "POST /-/npm/v1/security/audits",
		},
		{
			"an unpublish", http.MethodDelete, leftPad + "/-rev/1", "", http.StatusForbidden,
			"DELETE /left-pad/-rev/1",
		},
		{"another path", http.MethodGet, "https://example.com/-/whoami", "", http.StatusForbidden, "GET /-/whoami"},
		{
			"a query", http.MethodGet, leftPad + "?write=true", "", http.StatusForbidden,
			"GET /left-pad",
		},
		{
			"dot segments", http.MethodGet, "https://example.com/simple/../../etc/passwd", "", http.StatusForbidden,
			"GET /simple/../../etc/passwd",
		},
		{
			"encoded dots", http.MethodGet, "https://example.com/%2e%2e/secret", "", http.StatusForbidden,
			"GET /%2e%2e/secret",
		},
		{
			"another Host inside", http.MethodGet, leftPad, "evil.example",
			http.StatusForbidden, "evil.example (GET /left-pad)",
		},
		{"another host", http.MethodGet, "https://evil.example/left-pad", "", 0, "evil.example:443"},
	}
}

// @obligation AC-18
// TestAC18ProxyAllowsOnlyRegistryHostAndPaths proves package fetches from the registry pass through the
// TLS-terminating proxy, and every other host, method, path, query, a path walking out with dot segments, a CONNECT to
// another host, a TLS name or Host other than the registry and a registry with an untrusted certificate are refused,
// logged as builder-host-refused and never reach the registry.
func TestAC18ProxyAllowsOnlyRegistryHostAndPaths(t *testing.T) {
	f := newFixture(t, true)
	for _, c := range ac18Cases() {
		t.Run(c.name, func(t *testing.T) { f.passesOrRefuses(t, c.method, c.target, c.host, c.want, c.refused) })
	}
	t.Run("another TLS name", func(t *testing.T) {
		if got, _ := f.fetch(t, f.buildClient(t, "evil.example"), http.MethodGet, leftPad,
			"", nil); got != 0 {
			t.Fatalf("got %d, want no answer", got)
		}
		if !strings.Contains(string(f.log.bytes()), `"host":"evil.example"`) {
			t.Fatalf("the TLS name was not logged: %s", f.log.bytes())
		}
	})
	t.Run("an untrusted registry certificate", func(t *testing.T) {
		untrusted := newFixture(t, false)
		got, body := untrusted.fetch(t, untrusted.client, http.MethodGet, leftPad, "", nil)
		if got != http.StatusBadGateway || len(untrusted.registry.requests()) != 0 {
			t.Fatalf("got %d (%s) and the registry saw %v", got, body, untrusted.registry.requests())
		}
		if refused := RefusedHosts(untrusted.log.bytes()); len(refused) != 1 {
			t.Fatalf("refused %v", refused)
		}
	})
}

// @obligation AC-19
// TestAC19RefusalLogCarriesNoSecrets proves a refused request is logged with the build, host, method and path alone:
// its token, cookie, query and every header stay out of the log.
func TestAC19RefusalLogCarriesNoSecrets(t *testing.T) {
	f := newFixture(t, true)
	secret := http.Header{
		"Authorization": {"Bearer npm_s3cr3tT0ken"}, "Cookie": {"session=s3cr3tCookie"},
		"Npm-Otp": {"s3cr3tOtp"},
	}
	cases := []struct {
		name, method, target, want string
	}{
		{
			"a publish with a token", http.MethodPut, leftPad + "?token=s3cr3tQuery",
			`{"event":"builder-host-refused","build":"` + testBuild +
				`","host":"example.com:443","method":"PUT","path":"/left-pad"}`,
		},
		{
			"another host with a token", http.MethodGet, "https://evil.example/x?token=s3cr3tQuery",
			`{"event":"builder-host-refused","build":"` + testBuild +
				`","host":"evil.example:443","method":"CONNECT"}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f.fetch(t, f.client, c.method, c.target, "", secret)
			log := string(f.log.bytes())
			if !strings.Contains(log, c.want+"\n") {
				t.Fatalf("got log %s, want the line %s", log, c.want)
			}
			for _, leak := range []string{"s3cr3t", "Bearer", "Authorization", "Cookie", "token"} {
				if strings.Contains(log, leak) {
					t.Fatalf("the log holds %q: %s", leak, log)
				}
			}
		})
	}
}

// @obligation AC-20
// TestAC20RefusalIsShownInBuildOutput proves a build refused another host or a path is told, in the proxy's answer,
// one sentence naming what it asked for and that only the registry, and only package fetches from it, are allowed:
// as plain text for a host, and under error for a path inside the tunnel, the field npm prints in the build's
// output. The refused host is also what RefusedHosts gives the builder for its failure sentence.
func TestAC20RefusalIsShownInBuildOutput(t *testing.T) {
	f := newFixture(t, true)
	cases := []struct {
		name, method, target, want string
	}{
		{
			"a plain request for another host", http.MethodGet, f.proxy.URL + "/x",
			"The build asked for " + strings.TrimPrefix(f.proxy.URL, "http://") +
				", and a build may reach only the package registry example.com:443.\n",
		},
		{
			"a publish", http.MethodPut, leftPad,
			`{"error":"The build asked example.com:443 for PUT /left-pad, and a build may only fetch packages ` +
				`(GET or HEAD of package metadata and tarballs), never publish or reach any other path."}` + "\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, body := f.fetch(t, f.client, c.method, c.target, "", nil); got != http.StatusForbidden ||
				body != c.want {
				t.Fatalf("got %d %q, want 403 %q", got, body, c.want)
			}
		})
	}
	t.Run("a CONNECT to another host", func(t *testing.T) {
		want := "The build asked for evil.example:443, and a build may reach only the package registry " +
			"example.com:443.\n"
		if got := connectBody(t, strings.TrimPrefix(f.proxy.URL, "http://"), "evil.example:443"); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		if got := RefusedHosts(f.log.bytes()); !slices.Contains(got, "evil.example:443") {
			t.Fatalf("the builder reads refused %v", got)
		}
	})
}

// connectBody sends a CONNECT for host and gives the body of the proxy's answer.
func connectBody(t *testing.T, proxy, host string) string {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", proxy)
	if err != nil {
		t.Fatalf("dialling the proxy: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", host, host)
	answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("reading the proxy's answer: %v", err)
	}
	defer func() { _ = answer.Body.Close() }()
	body, _ := io.ReadAll(answer.Body)
	return string(body)
}

// @obligation AC-21
// TestAC21BuildCAIsInMemoryAndDestroyed proves the build's CA can sign only for the registry, never reaches the log
// or the disk as a private key, publishes only its certificate, and once destroyed signs nothing and serves no TLS.
func TestAC21BuildCAIsInMemoryAndDestroyed(t *testing.T) {
	t.Chdir(t.TempDir())
	f := newFixture(t, true)
	if got, _ := f.fetch(t, f.client, http.MethodGet, leftPad, "", nil); got != http.StatusOK {
		t.Fatalf("a fetch before the build ended got %d", got)
	}
	onlyForTheRegistry(t, f.ca)
	nothingPrivateWritten(t, f)
	destroyed(t, f)
}

// onlyForTheRegistry fails the test unless the CA is a CA for the registry name alone, for less than its lifetime.
func onlyForTheRegistry(t *testing.T, ca *CA) {
	t.Helper()
	cert := ca.Certificate()
	if !cert.IsCA || len(cert.PermittedDNSDomains) != 1 || cert.PermittedDNSDomains[0] != "example.com" ||
		cert.NotAfter.After(time.Now().Add(caLifetime)) {
		t.Fatalf("the CA is CA %t, for %v, until %v", cert.IsCA, cert.PermittedDNSDomains, cert.NotAfter)
	}
}

// nothingPrivateWritten fails the test unless the CA's certificate alone is published and no file or log line holds
// a private key.
func nothingPrivateWritten(t *testing.T, f *fixture) {
	t.Helper()
	published := CAFromLog(CALine(f.ca.PEM()))
	if !bytes.Equal(published, f.ca.PEM()) || bytes.Contains(published, []byte("PRIVATE")) {
		t.Fatalf("published %s", published)
	}
	files, err := os.ReadDir(".")
	if err != nil || len(files) != 0 || bytes.Contains(f.log.bytes(), []byte("PRIVATE")) {
		t.Fatalf("the proxy wrote %v and logged %s", files, f.log.bytes())
	}
}

// destroyed fails the test unless a destroyed CA signs nothing, has its scalar zeroed and serves no TLS.
func destroyed(t *testing.T, f *fixture) {
	t.Helper()
	key := f.ca.key
	f.ca.Destroy()
	_, err := f.ca.Leaf(time.Now())
	zeroed := key.D.Sign() == 0 //nolint:staticcheck // the test checks the deprecated scalar was zeroed
	if !errors.Is(err, ErrCADestroyed) || !f.ca.destroyed() || !zeroed {
		t.Fatalf("after the build ended: %v, destroyed %t, zeroed %t", err, f.ca.destroyed(), zeroed)
	}
	f.client.Transport.(*http.Transport).CloseIdleConnections()
	if got, _ := f.fetch(t, f.client, http.MethodGet, leftPad, "", nil); got != 0 {
		t.Fatalf("a fetch after the build ended got %d", got)
	}
}

// TestCAFromLogSkipsWhatIsNotACA proves a log line that is not the CA event, not a certificate, or a certificate that
// is not a CA gives nothing.
func TestCAFromLogSkipsWhatIsNotACA(t *testing.T) {
	ca, err := NewCA("example.com", time.Now())
	if err != nil {
		t.Fatalf("making the CA: %v", err)
	}
	signed, err := ca.Leaf(time.Now())
	if err != nil {
		t.Fatalf("signing a leaf: %v", err)
	}
	leaf := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signed.Certificate[0]}))
	cases := []struct {
		name string
		log  string
	}{
		{"not json", "not json\n"},
		{"another event", `{"event":"other","cert":"x"}` + "\n"},
		{"not a certificate", string(CALine([]byte("-----BEGIN KEY-----\nAA==\n-----END KEY-----\n")))},
		{"a leaf", string(CALine([]byte(leaf)))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CAFromLog([]byte(c.log)); got != nil {
				t.Fatalf("got %s, want nothing", got)
			}
		})
	}
	if _, err := sign(ca.Certificate(), ca.Certificate(), "not a key", ca.key); err == nil {
		t.Fatal("signing for a value that is not a key gave no error")
	}
	if got := registryName("registry.example"); got != "registry.example" {
		t.Fatalf("a registry with no port reads as %q", got)
	}
}

// TestProxyRefusesWhatItCannotServe proves an odd host is logged as unnamed, a hijack the server cannot give opens
// nothing, a handshake that fails ends the tunnel, and an unnamed path is logged as such.
func TestProxyRefusesWhatItCannotServe(t *testing.T) {
	f := newFixture(t, true)
	connectTo(t, strings.TrimPrefix(f.proxy.URL, "http://"), "a_b:1")
	if got := RefusedHosts(f.log.bytes()); len(got) != 1 || got[0] != "an unnamed host" {
		t.Fatalf("refused %v", got)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodConnect, "/", nil)
	request.Host = testRegistry
	(&Proxy{Registry: testRegistry, Log: f.log, CA: f.ca}).ServeHTTP(recorder, request)
	if recorder.Body.Len() != 0 {
		t.Fatalf("a hijack that failed wrote %q", recorder.Body.String())
	}
	status, conn := connectTo(t, strings.TrimPrefix(f.proxy.URL, "http://"), testRegistry)
	if status != http.StatusOK {
		t.Fatalf("the registry CONNECT got %d", status)
	}
	_, _ = io.WriteString(conn, "not a TLS hello\r\n\r\n")
	if _, err := io.ReadAll(conn); err != nil {
		t.Fatalf("the tunnel did not end cleanly: %v", err)
	}
	if got := loggedPath("/café"); got != "an unnamed path" {
		t.Fatalf("an odd path logged as %q", got)
	}
	if got := loggedPath("?x"); got != "" {
		t.Fatalf("an empty path logged as %q", got)
	}
}

func connectTo(t *testing.T, proxy, host string) (int, net.Conn) {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", proxy)
	if err != nil {
		t.Fatalf("dialling the proxy: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, _ = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", host, host)
	answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("reading the proxy's answer: %v", err)
	}
	_ = answer.Body.Close()
	return answer.StatusCode, conn
}

// TestServeStopsWithItsContext proves Serve publishes the build's CA certificate and no key, serves until its context
// ends, and an address it cannot listen on is an error.
func TestServeStopsWithItsContext(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a port: %v", err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	waitListening(t, address)
	if err := ServeProxy(t.Context(), "256.0.0.1:1", "r:443", io.Discard); err == nil {
		t.Fatal("an address that cannot be listened on gave no error")
	}
	if err := Serve(t.Context(), Settings{Address: address, Registry: "r:443", Log: failingLog{}}); err == nil {
		t.Fatal("a log that cannot be written gave no error")
	}
}

// waitListening serves the proxy on address, refuses another host through it, stops it and reads its log.
func waitListening(t *testing.T, address string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	log := &lockedLog{}
	served := make(chan error, 1)
	go func() {
		served <- Serve(ctx, Settings{Address: address, Registry: testRegistry, Build: testBuild, Log: log})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the proxy did not listen: %v", err)
		}
		runtime.Gosched()
	}
	if status, _ := connectTo(t, address, "evil.example:443"); status != http.StatusForbidden {
		t.Fatalf("got %d", status)
	}
	cancel()
	if err := <-served; err != nil {
		t.Fatalf("stopping: %v", err)
	}
	if CAFromLog(log.bytes()) == nil || bytes.Contains(log.bytes(), []byte("PRIVATE")) {
		t.Fatalf("the log %s", log.bytes())
	}
}

// failingLog refuses every write.
type failingLog struct{}

func (failingLog) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

// @obligation AC-28
// TestOnlyRegistry proves the proxy refuses another host and a plain HTTP request, logging each refused host, and
// lets a package fetch reach the registry alone.
func TestOnlyRegistry(t *testing.T) {
	f := newFixture(t, true)
	if got, _ := f.fetch(t, f.client, http.MethodGet, "https://example.org/left-pad", "", nil); got != 0 {
		t.Fatalf("another host got %d", got)
	}
	if got, _ := f.fetch(t, f.client, http.MethodGet, f.proxy.URL, "", nil); got != http.StatusForbidden {
		t.Fatalf("a plain request got %d", got)
	}
	if got, _ := f.fetch(t, f.client, http.MethodGet, leftPad, "", nil); got != http.StatusOK {
		t.Fatalf("the registry got %d", got)
	}
	want := []string{"example.org:443", strings.TrimPrefix(f.proxy.URL, "http://")}
	if got := RefusedHosts(f.log.bytes()); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got refused %v, want %v", got, want)
	}
	if got := f.registry.requests(); len(got) != 1 || got[0] != "GET /left-pad" {
		t.Fatalf("the registry saw %v", got)
	}
}
