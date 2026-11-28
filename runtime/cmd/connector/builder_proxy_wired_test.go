package main

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// proxyLog is a log the proxy writes from its own goroutines while the test reads it. Each write wakes a waiting
// test through wrote.
type proxyLog struct {
	mu    sync.Mutex
	out   strings.Builder
	wrote chan struct{}
}

func newProxyLog() *proxyLog { return &proxyLog{wrote: make(chan struct{}, 1)} }

func (l *proxyLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.out.Write(p)
	select {
	case l.wrote <- struct{}{}:
	default:
	}
	return n, err
}

func (l *proxyLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.out.String()
}

// freePort gives a port nothing on this machine listens on now.
func freePort(ctx context.Context, t *testing.T) string {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

// waitForLine waits until the proxy's log holds the text, failing when the proxy stops or the context ends first.
func waitForLine(ctx context.Context, t *testing.T, log *proxyLog, served <-chan error, text string) {
	t.Helper()
	for !strings.Contains(log.String(), text) {
		select {
		case <-log.wrote:
		case err := <-served:
			t.Fatalf("the proxy stopped before it logged %s: %v", text, err)
		case <-ctx.Done():
			t.Fatalf("the proxy never logged %s: %s", text, log.String())
		}
	}
}

// connectOther asks the proxy on the port to open a tunnel to a host that is not the registry, dialling again until
// the proxy listens or the context ends.
func connectOther(ctx context.Context, t *testing.T, port string) {
	t.Helper()
	retry := time.NewTicker(10 * time.Millisecond)
	defer retry.Stop()
	var dialer net.Dialer
	for {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			defer func() { _ = conn.Close() }()
			_, _ = conn.Write([]byte("CONNECT evil.example:443 HTTP/1.1\r\nHost: evil.example:443\r\n\r\n"))
			_, _ = bufio.NewReader(conn).ReadString('\n')
			return
		}
		select {
		case <-retry.C:
		case <-ctx.Done():
			t.Fatalf("the proxy never listened on port %s: %v", port, err)
		}
	}
}

// @obligation AC-19
// TestAC19TheConnectorProxyNamesTheBuildInEachRefusal runs the builder proxy command the connector image runs, with
// BAORI_BUILDER_BUILD set as the builder sets it, and finds the build named in the refusal line it logs. The proxy
// listens on a free port, so the test runs whatever else holds the proxy's usual port.
func TestAC19TheConnectorProxyNamesTheBuildInEachRefusal(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	port := freePort(ctx, t)
	log := newProxyLog()
	env := envFrom(map[string]string{builderSetting: builderAddr, "BAORI_BUILDER_BUILD": "baori-build-a"})
	served := make(chan error, 1)
	go func() { served <- builderProxyOn(ctx, local{env: env, out: log}, port) }()
	waitForLine(ctx, t, log, served, "builder-proxy-ca")
	connectOther(ctx, t, port)
	waitForLine(ctx, t, log, served, `"build":"baori-build-a"`)
}
