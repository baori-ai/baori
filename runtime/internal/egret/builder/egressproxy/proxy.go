// Package egressproxy is the build sandbox's only way out: the CONNECT proxy that reaches the package registry alone
// and logs every other host it refuses.
package egressproxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// ProxyPort is the port the egress proxy listens on, on the build's internal network under the alias proxy.
const ProxyPort = "3128"

// refusedEvent is the event a refused host is logged under.
const refusedEvent = "builder-host-refused"

// Proxy is the build's only way out: a CONNECT proxy that opens a tunnel to the registry host and port alone and
// refuses every other host, logging each refused host as one JSON line. A plain HTTP proxy request is refused too.
type Proxy struct {
	Registry string
	Log      io.Writer
	Dial     func(ctx context.Context, network, address string) (net.Conn, error)
	mu       sync.Mutex
}

// refusal is one logged refusal: the event and the host and port the build asked for. Two strings always encode.
type refusal struct {
	Event string `json:"event"`
	Host  string `json:"host"`
}

// ServeHTTP tunnels a CONNECT to the registry and refuses anything else with 403.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.Host)
	if r.Method != http.MethodConnect || host != p.Registry {
		p.refuse(host)
		http.Error(w, "the builder reaches only the package registry", http.StatusForbidden)
		return
	}
	upstream, err := p.Dial(r.Context(), "tcp", host)
	if err != nil {
		http.Error(w, "the package registry did not answer", http.StatusBadGateway)
		return
	}
	defer func() { _ = upstream.Close() }()
	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = client.Close() }()
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err == nil {
		tunnel(client, buffered, upstream)
	}
}

// tunnel copies both ways until either side closes.
func tunnel(client net.Conn, buffered *bufio.ReadWriter, upstream net.Conn) {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, buffered)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(client, upstream)
		done <- struct{}{}
	}()
	<-done
	_ = client.Close()
	_ = upstream.Close()
	<-done
}

// hostShape is what a logged host may look like; anything else a build asks for is logged as unnamed.
var hostShape = regexp.MustCompile(`^[a-z0-9.\-\[\]:]{1,261}$`)

func (p *Proxy) refuse(host string) {
	if !hostShape.MatchString(host) {
		host = "an unnamed host"
	}
	line, _ := json.Marshal(refusal{Event: refusedEvent, Host: host})
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.Log.Write(append(line, '\n'))
}

// ServeProxy runs the proxy on address until ctx ends, logging refused hosts to log. It is what the connector image
// runs on the build's network.
func ServeProxy(ctx context.Context, address, registry string, log io.Writer) error {
	dial := (&net.Dialer{Timeout: 30 * time.Second}).DialContext
	proxy := &Proxy{Registry: strings.ToLower(registry), Log: log, Dial: dial}
	server := &http.Server{Addr: address, Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdown)
	_ = server.Close()
	if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// RefusedHosts reads the hosts the proxy refused from its log, each once, in the order first refused.
func RefusedHosts(log []byte) []string {
	hosts := []string{}
	for line := range bytes.SplitSeq(log, []byte("\n")) {
		var read refusal
		if json.Unmarshal(line, &read) != nil || read.Event != refusedEvent || read.Host == "" {
			continue
		}
		if !slices.Contains(hosts, read.Host) {
			hosts = append(hosts, read.Host)
		}
	}
	return hosts
}
