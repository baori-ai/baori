// Package egressproxy is the build sandbox's only way out: a TLS-terminating proxy that reaches the package registry
// alone, lets through package fetches (GET and HEAD of package metadata and tarballs) and nothing else, and logs every
// host and path it refuses. Each build gets its own CA, made in memory when the proxy starts and destroyed when it
// stops; the builder trusts that CA inside the build, and the proxy checks the real registry certificate against the
// system roots upstream.
package egressproxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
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

// refusedEvent is the event a refused host or path is logged under.
const refusedEvent = "builder-host-refused"

// Proxy is the build's only way out. A CONNECT to the registry host and port is answered, then the proxy itself
// speaks TLS to the build with a leaf its per-build CA signed for the registry name, reads each request, and forwards
// only package fetches to the real registry over TLS checked against the system roots. Every other host, a plain HTTP
// proxy request, any other method or path, and an upstream that fails its certificate check are refused and logged as
// one JSON line naming the build, host, method and path; never a header, a query or a token.
type Proxy struct {
	Registry string
	Build    string
	Log      io.Writer
	CA       *CA
	Upstream http.RoundTripper
	paths    fetchPaths
	once     sync.Once
	mu       sync.Mutex
}

// refusal is one logged refusal: the event, the build, the host, method and path the build asked for, and for a fetch
// the registry left unanswered, that fixed reason.
type refusal struct {
	Event  string `json:"event"`
	Build  string `json:"build,omitempty"`
	Host   string `json:"host"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// reasonUnanswered marks a package fetch the proxy passed on that the registry did not answer, or answered with a
// certificate the system does not trust.
const reasonUnanswered = "registry-unanswered"

// ServeHTTP answers a CONNECT to the registry by terminating its TLS, and refuses anything else with 403.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.Host)
	if r.Method != http.MethodConnect || host != p.Registry {
		path := ""
		if r.Method != http.MethodConnect {
			path = loggedPath(r.URL.EscapedPath())
		}
		p.refuse(refusal{Host: host, Method: r.Method, Path: path})
		http.Error(w, onlyRegistry(host, p.Registry), http.StatusForbidden)
		return
	}
	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = client.Close() }()
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	p.session(r.Context(), &readerConn{Conn: client, reader: buffered.Reader})
}

// onlyRegistry is the one sentence a build that reached for another host is told.
func onlyRegistry(host, registry string) string {
	return fmt.Sprintf("The build asked for %s, and a build may reach only the package registry %s.",
		shownHost(host), registry)
}

// hostShape is what a logged host may look like; anything else a build asks for is logged as unnamed.
var hostShape = regexp.MustCompile(`^[a-z0-9.\-\[\]:]{1,261}$`)

func shownHost(host string) string {
	if !hostShape.MatchString(host) {
		return "an unnamed host"
	}
	return host
}

func (p *Proxy) refuse(entry refusal) {
	entry.Event, entry.Build, entry.Host = refusedEvent, p.Build, shownHost(entry.Host)
	line, _ := json.Marshal(entry)
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.Log.Write(append(line, '\n'))
}

// Settings is how the proxy is run: its address, the registry host and port, the build it serves and its log.
type Settings struct {
	Address  string
	Registry string
	Build    string
	Log      io.Writer
}

// ServeProxy runs the proxy on address until ctx ends, logging refusals to log. It is Serve with no build named.
func ServeProxy(ctx context.Context, address, registry string, log io.Writer) error {
	return Serve(ctx, Settings{Address: address, Registry: registry, Log: log})
}

// Serve makes the build's CA in memory, publishes its certificate in the log, and runs the proxy until ctx ends,
// when the CA's key is destroyed. It is what the connector image runs on the build's network.
func Serve(ctx context.Context, settings Settings) error {
	if settings.Log == nil {
		return errNoLog
	}
	registry := strings.ToLower(settings.Registry)
	ca, err := NewCA(registryName(registry), time.Now())
	if err != nil {
		return err
	}
	defer ca.Destroy()
	if _, err := settings.Log.Write(CALine(ca.PEM())); err != nil {
		return fmt.Errorf("publishing the build's CA certificate: %w", err)
	}
	proxy := &Proxy{
		Registry: registry, Build: settings.Build, Log: settings.Log, CA: ca, Upstream: upstream(),
	}
	return listen(ctx, settings.Address, proxy)
}

// errNoLog refuses a proxy with nowhere to publish its CA and refusals.
var errNoLog = errors.New("the builder proxy has no log to publish its CA and refusals to; " +
	"the connector passes its output")

// upstream is the transport to the real registry: no proxy of its own, TLS 1.2 or later checked against the system
// roots, and bodies passed through as the registry sent them.
func upstream() *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 2 * time.Minute,
		DisableCompression:    true,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       time.Minute,
	}
}

func listen(ctx context.Context, address string, proxy *Proxy) error {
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

// RefusedHosts reads what the proxy refused from its log, each once, in the order first refused: the host, and for a
// path refused on the registry itself, the method and path after it.
func RefusedHosts(log []byte) []string {
	hosts := []string{}
	for line := range bytes.SplitSeq(log, []byte("\n")) {
		var read refusal
		if json.Unmarshal(line, &read) != nil || read.Event != refusedEvent || read.Host == "" {
			continue
		}
		shown := read.Host
		if read.Method != "" && read.Method != http.MethodConnect && read.Path != "" && read.Path != "/" {
			shown = read.Host + " (" + read.Method + " " + read.Path + ")"
		}
		if !slices.Contains(hosts, shown) {
			hosts = append(hosts, shown)
		}
	}
	return hosts
}

// RegistryUnanswered reports whether the first refusal in the proxy's log, the one RefusedHosts names first, is a
// package fetch the registry did not answer, or answered with a certificate the system does not trust: the build
// asked for nothing wrong, the registry was out of reach.
func RegistryUnanswered(log []byte) bool {
	for line := range bytes.SplitSeq(log, []byte("\n")) {
		var read refusal
		if json.Unmarshal(line, &read) == nil && read.Event == refusedEvent && read.Host != "" {
			return read.Reason == reasonUnanswered
		}
	}
	return false
}
