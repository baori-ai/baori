// Package vendortest holds a fixture vendor for tests: an HTTPS server on an in-memory listener, so a synctest
// bubble's fake time drives its slow answers, with scripted answers per request, an execution counter, a record of
// every request and its headers, replayed idempotency keys and a resolver that rebinds. Nothing here reaches a network.
package vendortest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

// ErrClosed marks a dial to a fixture that has been closed.
var ErrClosed = errors.New("the fixture vendor is closed")

// Seen is one request the fixture received.
type Seen struct {
	Method string
	Host   string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

type replay struct {
	status int
	body   string
}

// Server is the fixture vendor. Its zero value is not usable: make one with New and Close it when done.
type Server struct {
	roots    *x509.CertPool
	listener *pipes
	server   *http.Server

	mu       sync.Mutex
	script   []Answer
	seen     []Seen
	dialed   []string
	executed int
	keys     map[string]replay
	verify   func(Seen) error
}

// New starts a fixture vendor whose certificate is valid for each host named.
func New(hosts ...string) *Server {
	certificate, roots := certify(hosts)
	s := &Server{roots: roots, listener: newPipes(), keys: map[string]replay{}}
	s.server = &http.Server{
		Handler:           http.HandlerFunc(s.serve),
		ReadHeaderTimeout: time.Minute,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{certificate}, NextProtos: []string{"http/1.1"}},
	}
	go func() { _ = s.server.ServeTLS(s.listener, "", "") }()
	return s
}

// Close stops the server and refuses every later dial.
func (s *Server) Close() {
	_ = s.server.Close()
}

// Roots is the pool that trusts the fixture's certificate.
func (s *Server) Roots() *x509.CertPool {
	return s.roots
}

// Dial connects to the fixture whatever the address, and records the address dialled.
func (s *Server) Dial(_ context.Context, _, address string) (net.Conn, error) {
	s.mu.Lock()
	s.dialed = append(s.dialed, address)
	s.mu.Unlock()
	return s.listener.dial()
}

// Transport is a transport that reaches the fixture for any host, trusting its certificate, with no proxy.
func (s *Server) Transport() *http.Transport {
	return &http.Transport{
		DialContext:     s.Dial,
		TLSClientConfig: &tls.Config{RootCAs: s.roots, MinVersion: tls.VersionTLS12},
	}
}

// Script sets the answers of the next requests in order. The last answer repeats; with none, each request is
// answered 200 with an empty JSON object and executes.
func (s *Server) Script(answers ...Answer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.script = append([]Answer(nil), answers...)
}

// Verify makes the fixture check every later request with the check given, such as a SigV4's Verify, and answer
// one that fails 403 without carrying anything out.
func (s *Server) Verify(check func(Seen) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.verify = check
}

// Seen gives every request received so far.
func (s *Server) Seen() []Seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Seen(nil), s.seen...)
}

// Dialed gives every address dialled so far.
func (s *Server) Dialed() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.dialed...)
}

// Open is how many connections dialled to the fixture the caller has not closed yet.
func (s *Server) Open() int {
	return int(s.listener.open.Load())
}

// Executed is how many requests carried out the vendor's action.
func (s *Server) Executed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.executed
}

func (s *Server) next(seen Seen) Answer {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := len(s.seen)
	s.seen = append(s.seen, seen)
	if s.verify != nil && s.verify(seen) != nil {
		return forbidden()
	}
	if len(s.script) == 0 {
		return Answer{Status: http.StatusOK, Body: "{}", Execute: true}
	}
	return s.script[min(at, len(s.script)-1)]
}

// execute carries the action out once per idempotency key: a repeated key answers the first result and executes
// nothing. It gives the answer to send.
func (s *Server) execute(key string, answer Answer) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if first, ok := s.keys[key]; ok && key != "" && !answer.Busy {
		return first.status, first.body
	}
	if answer.Execute {
		s.executed++
		if key != "" {
			s.keys[key] = replay{status: answer.status(), body: answer.Body}
		}
	}
	return answer.status(), answer.Body
}
