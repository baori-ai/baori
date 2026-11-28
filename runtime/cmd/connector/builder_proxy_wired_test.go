package main

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
)

// proxyLog is a log the proxy writes from its own goroutines while the test reads it.
type proxyLog struct {
	mu  sync.Mutex
	out strings.Builder
}

func (l *proxyLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.out.Write(p)
}

func (l *proxyLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.out.String()
}

// connectOther asks the proxy on its fixed port to open a tunnel to a host that is not the registry.
func connectOther(t *testing.T) bool {
	t.Helper()
	dialer := net.Dialer{Timeout: time.Second}
	conn, err := dialer.DialContext(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", egressproxy.ProxyPort))
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte("CONNECT evil.example:443 HTTP/1.1\r\nHost: evil.example:443\r\n\r\n"))
	_, _ = bufio.NewReader(conn).ReadString('\n')
	return true
}

// @obligation AC-19
// TestAC19TheConnectorProxyNamesTheBuildInEachRefusal runs the builder proxy command the connector image runs, with
// BAORI_BUILDER_BUILD set as the builder sets it, and finds the build named in the refusal line it logs.
func TestAC19TheConnectorProxyNamesTheBuildInEachRefusal(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	log := &proxyLog{}
	env := envFrom(map[string]string{builderSetting: builderAddr, "BAORI_BUILDER_BUILD": "baori-build-a"})
	served := make(chan error, 1)
	go func() { served <- builderProxy(ctx, local{env: env, out: log}) }()
	for range 50 {
		select {
		case err := <-served:
			t.Skipf("the proxy port %s is taken on this machine: %v", egressproxy.ProxyPort, err)
		default:
		}
		if strings.Contains(log.String(), "builder-proxy-ca") && connectOther(t) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for range 50 {
		if strings.Contains(log.String(), `"build":"baori-build-a"`) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the refusal line does not name the build: %s", log.String())
}
