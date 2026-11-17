// Package connector reaches the far side of a connection for the guard. For an mcp connection it builds the outbound
// MCP client from the compiled connections file and the guard's own environment: the address and the plain headers
// from the file, the token and the secret headers from the environment by key name, and the connection's own egress,
// so the key leaves only for a host the connection may reach. Nothing here writes a key to a log, an event or an error.
package connector

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

// ErrUnknown marks a connection the connections file does not hold as an mcp connection.
var ErrUnknown = errors.New("the connection is not an mcp connection")

// ErrNoKey marks a connection whose key or token is not set in the guard's environment.
var ErrNoKey = errors.New("the key is not set")

const (
	settingURL     = "url"
	settingToken   = "token"
	settingHeaders = "headers"
	headerPrefix   = settingHeaders + "."
)

// Source is what a client is built from: the compiled connections, the guard's environment, where to log and the
// fence every live request crosses, the system's unless a test names another. Pinning marks the build's tool list
// fetch through baori-guard mcp, which is not a live run: it reaches its connection's hosts with no address check.
type Source struct {
	Table   *connections.Table
	Env     func(string) string
	Logger  *slog.Logger
	Fence   connections.Fence
	Pinning bool
	// Tokens is the guard's custody of person sign-ins. Nil refuses a person connection's call with a sentence.
	Tokens Tokens
}

// network is the fenced network of one connection, its answers capped at the limit, none when it is zero.
func (s Source) network(name string, limit int64) http.RoundTripper {
	if s.Pinning {
		transport, _ := http.DefaultTransport.(*http.Transport)
		plain := transport.Clone()
		plain.Proxy = nil
		return s.Table.Transport(name, plain)
	}
	return s.Table.Network(name, s.Fence, limit)
}

func plainHeaders(connection connections.Connection) map[string]string {
	headers := map[string]string{}
	stated, _ := connection.Settings[settingHeaders].(map[string]any)
	for name, value := range stated {
		if text, ok := value.(string); ok {
			headers[name] = text
		}
	}
	return headers
}

// NewClient builds the MCP client of one connection. A key the connection reads and the environment does not hold
// is named, by its name only.
func NewClient(source Source, name string) (*client.Client, error) {
	if source.Table == nil || source.Table.Driver(name) != connections.DriverMCP {
		return nil, fmt.Errorf("%w: %s. Name a connection with driver mcp from config/connections.ts and "+
			"run baori build", ErrUnknown, name)
	}
	connection := source.Table.Connections[name]
	address, _ := connection.Settings[settingURL].(string)
	transport, err := signedTransport(source, name, source.network(name, 0))
	if err != nil {
		return nil, err
	}
	options := client.Options{
		Connection: name, URL: address, Headers: plainHeaders(connection), Logger: source.Logger,
		Transport: transport,
	}
	if connection.SignIn != nil {
		return client.New(options), nil
	}
	for _, read := range connection.Env {
		value := source.Env(read.Key)
		if value == "" {
			return nil, fmt.Errorf("%w: connection %s needs %s. Set it in .env or the environment",
				ErrNoKey, name, read.Key)
		}
		if read.Setting == settingToken {
			options.Token = value
		}
		if header, found := strings.CutPrefix(read.Setting, headerPrefix); found {
			options.Headers[header] = value
		}
	}
	return client.New(options), nil
}

// signed is the transport of an mcp connection that signs in: every request gets the connection's credential from
// its sign-in, the key as it is, a minted token, or the run's person's token, before it leaves through the fence.
type signed struct {
	signIn *SignIn
	next   http.RoundTripper
}

func (s signed) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Del("Authorization")
	if err := s.signIn.Sign(request); err != nil {
		return nil, err
	}
	return s.next.RoundTrip(request)
}

// signedTransport wraps the fenced network of an mcp connection with its sign-in, when the connection declares one.
// A token is minted through the same fenced network, so it is asked for and sent only to the connection's hosts.
func signedTransport(source Source, name string, network http.RoundTripper) (http.RoundTripper, error) {
	if source.Table.Connections[name].SignIn == nil {
		return network, nil
	}
	doer := &http.Client{
		Transport:     network,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	signIn, err := NewSignIn(source, name, doer, nil)
	if err != nil {
		return nil, err
	}
	return signed{signIn: signIn, next: network}, nil
}
