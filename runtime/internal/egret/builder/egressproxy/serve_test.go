package egressproxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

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
