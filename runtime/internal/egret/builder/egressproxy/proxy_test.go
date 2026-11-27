package egressproxy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// npmRegistry is the registry host and port the proxy lets a build reach.
const npmRegistry = "registry.npmjs.org:443"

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

// echoDial stands in for the registry: every dial reaches a peer that echoes what it reads. A dial to fail.example
// fails.
func echoDial(dialled *[]string) func(context.Context, string, string) (net.Conn, error) {
	return func(_ context.Context, _, address string) (net.Conn, error) {
		*dialled = append(*dialled, address)
		if strings.HasPrefix(address, "fail.example") {
			return nil, errors.New("no route")
		}
		client, server := net.Pipe()
		go func() {
			_, _ = io.Copy(server, server)
		}()
		return client, nil
	}
}

func connect(t *testing.T, proxy, host string) (int, net.Conn) {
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

// plainRefused fails the test unless a plain HTTP proxy request for evil.example is refused.
func plainRefused(t *testing.T, proxy string) {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, proxy, nil)
	request.Host = "evil.example"
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("a plain request: %v", err)
	}
	_ = answer.Body.Close()
	if answer.StatusCode != http.StatusForbidden {
		t.Fatalf("a plain request got %d", answer.StatusCode)
	}
}

// @obligation AC-28
// TestOnlyRegistry proves the proxy refuses example.com and a plain HTTP request, logging each refused host, and opens
// a working tunnel to the registry host alone.
func TestOnlyRegistry(t *testing.T) {
	log := &lockedLog{}
	dialled := []string{}
	proxy := &Proxy{Registry: npmRegistry, Log: log, Dial: echoDial(&dialled)}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	address := strings.TrimPrefix(server.URL, "http://")
	if status, _ := connect(t, address, "example.com:443"); status != http.StatusForbidden {
		t.Fatalf("example.com got %d", status)
	}
	plainRefused(t, server.URL)
	status, tunnel := connect(t, address, npmRegistry)
	if status != http.StatusOK {
		t.Fatalf("the registry got %d", status)
	}
	_, _ = io.WriteString(tunnel, "ping")
	echoed := make([]byte, 4)
	if _, err := io.ReadFull(tunnel, echoed); err != nil || string(echoed) != "ping" {
		t.Fatalf("the tunnel echoed %q %v", echoed, err)
	}
	if got := RefusedHosts(log.bytes()); len(got) != 2 || got[0] != "example.com:443" || got[1] != "evil.example" {
		t.Fatalf("refused hosts %v", got)
	}
	if len(dialled) != 1 || dialled[0] != npmRegistry {
		t.Fatalf("dialled %v", dialled)
	}
}

// TestProxyNamesNoOddHostAndAnswersAFailedDial proves a host outside the host shape is logged as unnamed, each refused
// host is read once, and a registry that does not answer is a 502.
func TestProxyNamesNoOddHostAndAnswersAFailedDial(t *testing.T) {
	log := &lockedLog{}
	dialled := []string{}
	proxy := &Proxy{Registry: "fail.example:443", Log: log, Dial: echoDial(&dialled)}
	server := httptest.NewServer(proxy)
	t.Cleanup(server.Close)
	address := strings.TrimPrefix(server.URL, "http://")
	if status, _ := connect(t, address, "fail.example:443"); status != http.StatusBadGateway {
		t.Fatalf("a failed dial got %d", status)
	}
	connect(t, address, "a_b:1")
	connect(t, address, "a_c:1")
	got := RefusedHosts(append(log.bytes(), []byte("not json\n{\"event\":\"other\",\"host\":\"x\"}\n")...))
	if len(got) != 1 || got[0] != "an unnamed host" {
		t.Fatalf("refused hosts %v", got)
	}
}

// TestAProxyThatCannotTakeTheConnectionOpensNoTunnel proves a CONNECT to the registry on a connection the proxy cannot
// take over answers nothing and leaves the registry closed.
func TestAProxyThatCannotTakeTheConnectionOpensNoTunnel(t *testing.T) {
	dialled := []string{}
	proxy := &Proxy{Registry: npmRegistry, Log: &lockedLog{}, Dial: echoDial(&dialled)}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodConnect, "/", nil)
	request.Host = npmRegistry
	proxy.ServeHTTP(recorder, request)
	if len(dialled) != 1 || recorder.Body.Len() != 0 {
		t.Fatalf("got %v dialled and %q written", dialled, recorder.Body.String())
	}
}

// TestServeProxyStopsWithItsContext proves the proxy serves on its address until its context ends, and an address
// it cannot listen on is an error.
func TestServeProxyStopsWithItsContext(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a port: %v", err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- ServeProxy(ctx, address, npmRegistry, io.Discard) }()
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
	if status, _ := connect(t, address, "example.com:443"); status != http.StatusForbidden {
		t.Fatalf("got %d", status)
	}
	cancel()
	if err := <-served; err != nil {
		t.Fatalf("stopping: %v", err)
	}
	if err := ServeProxy(t.Context(), "256.0.0.1:1", "r:443", io.Discard); err == nil {
		t.Fatal("an address that cannot be listened on gave no error")
	}
}
