package egressproxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// requestWait is how long the proxy waits for the build's next request inside a tunnel.
const requestWait = 2 * time.Minute

// hopHeaders are the headers that belong to one connection and are never passed on.
func hopHeaders() []string {
	return []string{
		"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer",
		"Transfer-Encoding", "Upgrade",
	}
}

// readerConn is a hijacked connection whose first bytes may already sit in the server's read buffer.
type readerConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *readerConn) Read(b []byte) (int, error) {
	return c.reader.Read(b)
}

// tlsConfig is the build side of the tunnel: the registry leaf the build's CA signs, and only for the registry name.
func (p *Proxy) tlsConfig() *tls.Config {
	host := registryName(p.Registry)
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if hello.ServerName != "" && !strings.EqualFold(hello.ServerName, host) {
				p.refuse(refusal{Host: strings.ToLower(hello.ServerName), Method: http.MethodConnect})
				return nil, ErrNotRegistry
			}
			return p.CA.Leaf(time.Now())
		},
	}
}

// session speaks TLS to the build over the tunnel and answers its requests one at a time until it stops or one is
// refused.
func (p *Proxy) session(ctx context.Context, client net.Conn) {
	p.once.Do(func() { p.paths = newFetchPaths() })
	conn := tls.Server(client, p.tlsConfig())
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(requestWait))
	if err := conn.HandshakeContext(ctx); err != nil {
		return
	}
	reader := bufio.NewReader(conn)
	for {
		_ = conn.SetDeadline(time.Now().Add(requestWait))
		request, err := http.ReadRequest(reader)
		if err != nil {
			return
		}
		_ = conn.SetDeadline(time.Time{})
		if !p.exchange(ctx, conn, request) {
			return
		}
	}
}

// exchange answers one request from inside the tunnel and reports whether the tunnel stays open.
func (p *Proxy) exchange(ctx context.Context, out io.Writer, request *http.Request) bool {
	defer func() { _ = request.Body.Close() }()
	path := loggedPath(request.RequestURI)
	if !sameHost(request.Host, p.Registry) {
		p.refuse(refusal{Host: strings.ToLower(request.Host), Method: request.Method, Path: path})
		answer(out, request, http.StatusForbidden, onlyRegistry(strings.ToLower(request.Host), p.Registry))
		return false
	}
	if !p.paths.allows(request.Method, request.RequestURI) {
		p.refuse(refusal{Host: p.Registry, Method: request.Method, Path: path})
		answer(out, request, http.StatusForbidden, onlyFetches(request.Method, path, p.Registry))
		return false
	}
	response, err := p.forward(ctx, request)
	if err != nil {
		p.refuse(refusal{Host: p.Registry, Method: request.Method, Path: path, Reason: reasonUnanswered})
		answer(out, request, http.StatusBadGateway, fmt.Sprintf("The package registry %s did not answer, or "+
			"answered with a certificate the system does not trust, so the build cannot fetch from it; check the "+
			"registry and build again.",
			p.Registry))
		return false
	}
	defer func() { _ = response.Body.Close() }()
	for _, name := range hopHeaders() {
		response.Header.Del(name)
	}
	response.Proto, response.ProtoMajor, response.ProtoMinor = "HTTP/1.1", 1, 1
	if err := response.Write(out); err != nil {
		return false
	}
	return !request.Close && !response.Close
}

// onlyFetches is the one sentence a build that asked the registry for something other than a package fetch is told.
func onlyFetches(method, path, registry string) string {
	return fmt.Sprintf("The build asked %s for %s %s, and a build may only fetch packages (GET or HEAD of package "+
		"metadata and tarballs), never publish or reach any other path.", registry, method, path)
}

// sameHost reports whether a request's Host names the registry, with or without its port.
func sameHost(host, registry string) bool {
	host = strings.ToLower(host)
	return host == registry || (host == registryName(registry) && strings.HasSuffix(registry, ":443"))
}

// forward sends a package fetch to the real registry, with the build's headers but none that belong to the
// connection. The target is the pinned registry and a path allows already checked, never a host the build names.
func (p *Proxy) forward(ctx context.Context, request *http.Request) (*http.Response, error) {
	target := "https://" + strings.TrimSuffix(p.Registry, ":443") + request.RequestURI
	out, err := http.NewRequestWithContext(ctx, request.Method, target, http.NoBody) //nolint:gosec // pinned host
	if err != nil {
		return nil, fmt.Errorf("building the registry request: %w", err)
	}
	out.Header = request.Header.Clone()
	for _, name := range hopHeaders() {
		out.Header.Del(name)
	}
	response, err := p.Upstream.RoundTrip(out)
	if err != nil {
		return nil, fmt.Errorf("reaching the package registry: %w", err)
	}
	return response, nil
}

// answer writes the proxy's own response and closes the tunnel after it. The body is the one sentence under error,
// the field npm prints after the status in the build's output.
func answer(out io.Writer, request *http.Request, status int, sentence string) {
	encoded, _ := json.Marshal(struct {
		Error string `json:"error"`
	}{Error: sentence})
	body := string(encoded) + "\n"
	response := &http.Response{
		StatusCode: status, ProtoMajor: 1, ProtoMinor: 1, Request: request, Close: true,
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
	_ = response.Write(out)
}
